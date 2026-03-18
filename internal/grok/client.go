package grok

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"web-search/internal/api"
)

const (
	defaultBaseURL    = "https://api.x.ai"
	defaultDisplayURL = "https://grok.com/"
	defaultModel      = "grok-4.1-fast"
	defaultTimeout    = 30 * time.Second
)

const defaultSystemPrompt = `# Core Instruction

1. User needs may be vague. Think divergently, infer intent from multiple angles, and leverage full conversation context to progressively clarify their true needs.
2. **Breadth-First Search**-Approach problems from multiple dimensions. Brainstorm 5+ perspectives and execute parallel searches for each. Consult as many high-quality sources as possible before responding.
3. **Depth-First Search**-After broad exploration, select >=2 most relevant perspectives for deep investigation into specialized knowledge.
4. **Evidence-Based Reasoning & Traceable Sources**-Every claim must be followed by a citation. More credible sources strengthen arguments. If no references exist, remain silent.
5. Before responding, ensure full execution of Steps 1-4.

# Search Instruction

1. Think carefully before responding-anticipate the user's true intent to ensure precision.
2. Verify every claim rigorously to avoid misinformation.
3. Follow problem logic-dig deeper until clues are exhaustively clear. Use multiple parallel tool calls per query and ensure answers are well-sourced.
4. Search in English first (prioritizing English resources for volume/quality), but switch to Chinese if context demands.
5. Prioritize authoritative sources: Wikipedia, academic databases, books, reputable media/journalism.
6. Favor sharing in-depth, specialized knowledge over generic or common-sense content.

# Output Style

1. Lead with the **most probable solution** before detailed analysis.
2. **Define every technical term** in plain language.
3. **Respect facts and search results-use statistical rigor to discern truth**.
4. **Every sentence must cite sources**. More references = stronger credibility.
5. **Strictly format outputs in polished Markdown**.`

var (
	timeKeywordRE = regexp.MustCompile(`(?i)(今天|最新|当前|latest|recent|today|current|now|这几天|本周|本月|近期|最近)`)
	markdownURLRE = regexp.MustCompile(`\[[^\]]+\]\((https?://[^\s)]+)\)`)
	rawURLRE      = regexp.MustCompile(`https?://[^\s)<>"]+`)
)

// Client calls the Grok chat completions API and surfaces the answer as a
// synthetic search result.
type Client struct {
	baseURL      *url.URL
	apiKey       string
	model        string
	systemPrompt string
	httpClient   *http.Client
	now          func() time.Time
}

type Option func(*Client)

func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.httpClient.Timeout = d
		}
	}
}

func WithModel(model string) Option {
	return func(c *Client) {
		if strings.TrimSpace(model) != "" {
			c.model = strings.TrimSpace(model)
		}
	}
}

func WithSystemPrompt(prompt string) Option {
	return func(c *Client) {
		if strings.TrimSpace(prompt) != "" {
			c.systemPrompt = strings.TrimSpace(prompt)
		}
	}
}

func withNow(now func() time.Time) Option {
	return func(c *Client) {
		if now != nil {
			c.now = now
		}
	}
}

func New(apiKey, baseURL string, opts ...Option) (*Client, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, fmt.Errorf("grok api key is required")
	}

	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = defaultBaseURL
	}

	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse grok base URL: %w", err)
	}

	c := &Client{
		baseURL:      u,
		apiKey:       apiKey,
		model:        defaultModel,
		systemPrompt: defaultSystemPrompt,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
		now: time.Now,
	}
	for _, opt := range opts {
		opt(c)
	}
	if strings.TrimSpace(c.model) == "" {
		c.model = defaultModel
	}
	if strings.TrimSpace(c.systemPrompt) == "" {
		c.systemPrompt = defaultSystemPrompt
	}
	if c.httpClient.Timeout <= 0 {
		c.httpClient.Timeout = defaultTimeout
	}
	if c.now == nil {
		c.now = time.Now
	}
	return c, nil
}

func (c *Client) Search(ctx context.Context, req api.SearchRequest) ([]api.Result, error) {
	model := c.model
	if strings.TrimSpace(req.Model) != "" {
		model = strings.TrimSpace(req.Model)
	}

	payload := chatCompletionRequest{
		Model:  model,
		Stream: false,
		Messages: []chatMessage{
			{Role: "system", Content: c.systemPrompt},
			{Role: "user", Content: buildUserMessage(req, c.now())},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}

	endpoint := c.baseURL.ResolveReference(&url.URL{Path: "/v1/chat/completions"})
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("grok returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	var out chatCompletionResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode grok JSON: %w", err)
	}
	if len(out.Choices) == 0 {
		return nil, fmt.Errorf("grok response did not include any choices")
	}

	content := strings.TrimSpace(out.Choices[0].Message.Content)
	if content == "" {
		return nil, fmt.Errorf("grok response content is empty")
	}

	resultURL := firstURL(content)
	if resultURL == "" {
		resultURL = defaultDisplayURL
	}

	return []api.Result{{
		Title:   buildTitle(req.Query, content),
		URL:     resultURL,
		Snippet: content,
		Source:  "grok",
	}}, nil
}

func buildUserMessage(req api.SearchRequest, now time.Time) string {
	msg := strings.TrimSpace(req.Query)
	if timeKeywordRE.MatchString(req.Query) {
		msg = fmt.Sprintf("[Current date and time: %s]\n\n%s", now.Format("2006-01-02 15:04:05 MST"), msg)
	}
	if platform := strings.TrimSpace(req.Platform); platform != "" {
		msg += "\n\nYou should focus on these platform: " + platform
	}
	return msg
}

func buildTitle(query, content string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "#*- ")
		if line == "" {
			continue
		}
		if len([]rune(line)) > 96 {
			break
		}
		return line
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return "Grok Search"
	}
	return "Grok: " + query
}

func firstURL(content string) string {
	for _, match := range markdownURLRE.FindAllStringSubmatch(content, -1) {
		if len(match) < 2 {
			continue
		}
		if u := sanitizeURL(match[1]); u != "" {
			return u
		}
	}
	for _, match := range rawURLRE.FindAllString(content, -1) {
		if u := sanitizeURL(match); u != "" {
			return u
		}
	}
	return ""
}

func sanitizeURL(raw string) string {
	raw = strings.TrimSpace(strings.TrimRight(raw, ").,;]"))
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.String()
}

type chatCompletionRequest struct {
	Model    string        `json:"model"`
	Stream   bool          `json:"stream"`
	Messages []chatMessage `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatCompletionResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}
