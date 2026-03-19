package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"web-search/internal/api"
)

const (
	defaultBaseURL = "https://ollama.com"
	defaultTimeout = 20 * time.Second
)

// Client calls Ollama's hosted web search/web fetch APIs and normalizes results.
type Client struct {
	baseURL    *url.URL
	apiKey     string
	httpClient *http.Client
	params     Params
}

// Params controls the Ollama web search request payload.
//
// Defaults are:
//   - MaxResults: 5
//
// Note: query is supplied per-request.
type Params struct {
	MaxResults int
}

func DefaultParams() Params {
	return Params{MaxResults: 5}
}

type Option func(*Client)

func WithParams(p Params) Option {
	return func(c *Client) {
		if p.MaxResults > 0 {
			c.params.MaxResults = p.MaxResults
		}
	}
}

func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.httpClient.Timeout = d
		}
	}
}

// New creates an Ollama web search client.
//
// apiKey is required.
// baseURL may be empty, in which case https://ollama.com is used.
func New(apiKey, baseURL string, opts ...Option) (*Client, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, fmt.Errorf("ollama api key is required")
	}

	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = defaultBaseURL
	}

	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse ollama base URL: %w", err)
	}

	c := &Client{
		baseURL: u,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
		params: DefaultParams(),
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.params.MaxResults <= 0 {
		c.params.MaxResults = 5
	}
	if c.httpClient.Timeout <= 0 {
		c.httpClient.Timeout = defaultTimeout
	}
	return c, nil
}

func (c *Client) Search(ctx context.Context, req api.SearchRequest) ([]api.Result, error) {
	endpoint := c.baseURL.ResolveReference(&url.URL{Path: "/api/web_search"})

	payload := ollamaSearchRequest{Query: req.Query}
	if maxResults := firstPositive(req.MaxResults, c.params.MaxResults); maxResults > 0 {
		payload.MaxResults = maxResults
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}

	httpReq, err := c.newJSONRequest(ctx, http.MethodPost, endpoint.String(), body)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("ollama returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	var or ollamaResponse
	if err := json.NewDecoder(resp.Body).Decode(&or); err != nil {
		return nil, fmt.Errorf("decode ollama JSON: %w", err)
	}

	results := make([]api.Result, 0, len(or.Results))
	for _, item := range or.Results {
		link := strings.TrimSpace(item.URL)
		if link == "" {
			continue
		}
		results = append(results, api.Result{
			Title:   strings.TrimSpace(item.Title),
			URL:     link,
			Snippet: strings.TrimSpace(item.Content),
			Source:  "ollama",
		})
	}

	return results, nil
}

func (c *Client) Read(ctx context.Context, targetURL string) ([]byte, error) {
	targetURL, err := normalizeTargetURL(targetURL)
	if err != nil {
		return nil, err
	}

	endpoint := c.baseURL.ResolveReference(&url.URL{Path: "/api/web_fetch"})
	body, err := json.Marshal(ollamaFetchRequest{URL: targetURL})
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}

	httpReq, err := c.newJSONRequest(ctx, http.MethodPost, endpoint.String(), body)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("ollama returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	var fr ollamaFetchResponse
	if err := json.NewDecoder(resp.Body).Decode(&fr); err != nil {
		return nil, fmt.Errorf("decode ollama JSON: %w", err)
	}

	return renderFetchResponse(fr), nil
}

func (c *Client) newJSONRequest(ctx context.Context, method, endpoint string, body []byte) (*http.Request, error) {
	httpReq, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	return httpReq, nil
}

func renderFetchResponse(fr ollamaFetchResponse) []byte {
	var b strings.Builder

	title := strings.TrimSpace(fr.Title)
	if title != "" {
		b.WriteString("# ")
		b.WriteString(title)
		b.WriteString("\n\n")
	}

	content := strings.TrimSpace(fr.Content)
	if content != "" {
		b.WriteString(content)
	}

	links := dedupeNonEmpty(fr.Links)
	if len(links) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("Links:\n")
		for _, link := range links {
			b.WriteString("- ")
			b.WriteString(link)
			b.WriteString("\n")
		}
	}

	return []byte(strings.TrimSpace(b.String()))
}

func dedupeNonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func normalizeTargetURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("url is required")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return "", fmt.Errorf("url must use http or https")
	}
	return raw, nil
}

func firstPositive(values ...int) int {
	for _, v := range values {
		if v > 0 {
			return v
		}
	}
	return 0
}

type ollamaSearchRequest struct {
	Query      string `json:"query"`
	MaxResults int    `json:"max_results,omitempty"`
}

type ollamaResponse struct {
	Results []ollamaResult `json:"results"`
}

type ollamaResult struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Content string `json:"content"`
}

type ollamaFetchRequest struct {
	URL string `json:"url"`
}

type ollamaFetchResponse struct {
	Title   string   `json:"title"`
	Content string   `json:"content"`
	Links   []string `json:"links"`
}
