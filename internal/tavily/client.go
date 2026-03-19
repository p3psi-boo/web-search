package tavily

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
	defaultBaseURL = "https://api.tavily.com"
	defaultTimeout = 20 * time.Second
)

// Client calls the Tavily search API and normalizes results.
type Client struct {
	baseURL    *url.URL
	masterKey  string
	httpClient *http.Client
	params     Params
}

// Params controls the Tavily search request payload.
//
// Defaults are:
//   - SearchDepth: basic
//   - MaxResults: 5
//   - Topic: general
//   - TimeRange: empty
//   - IncludeAnswer: false
//   - IncludeRawContent: false
//
// Note: query is supplied per-request.
type Params struct {
	SearchDepth       string
	MaxResults        int
	Topic             string
	TimeRange         string
	IncludeAnswer     bool
	IncludeRawContent bool
}

func DefaultParams() Params {
	return Params{
		SearchDepth:       "basic",
		MaxResults:        5,
		Topic:             "general",
		TimeRange:         "",
		IncludeAnswer:     false,
		IncludeRawContent: false,
	}
}

type Option func(*Client)

func WithParams(p Params) Option {
	return func(c *Client) {
		if strings.TrimSpace(p.SearchDepth) != "" {
			c.params.SearchDepth = strings.TrimSpace(p.SearchDepth)
		}
		if p.MaxResults > 0 {
			c.params.MaxResults = p.MaxResults
		}
		if strings.TrimSpace(p.Topic) != "" {
			c.params.Topic = strings.TrimSpace(p.Topic)
		}
		if strings.TrimSpace(p.TimeRange) != "" {
			c.params.TimeRange = strings.TrimSpace(p.TimeRange)
		}
		c.params.IncludeAnswer = p.IncludeAnswer
		c.params.IncludeRawContent = p.IncludeRawContent
	}
}

func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.httpClient.Timeout = d
		}
	}
}

// New creates a Tavily client.
//
// masterKey is required.
// baseURL may be empty, in which case https://api.tavily.com is used.
func New(masterKey, baseURL string, opts ...Option) (*Client, error) {
	masterKey = strings.TrimSpace(masterKey)
	if masterKey == "" {
		return nil, fmt.Errorf("tavily master key is required")
	}

	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = defaultBaseURL
	}

	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse tavily base URL: %w", err)
	}

	c := &Client{
		baseURL:   u,
		masterKey: masterKey,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
		params: DefaultParams(),
	}
	for _, opt := range opts {
		opt(c)
	}
	if strings.TrimSpace(c.params.SearchDepth) == "" {
		c.params.SearchDepth = "basic"
	}
	if c.params.MaxResults <= 0 {
		c.params.MaxResults = 5
	}
	if strings.TrimSpace(c.params.Topic) == "" {
		c.params.Topic = "general"
	}
	if c.httpClient.Timeout <= 0 {
		c.httpClient.Timeout = defaultTimeout
	}
	return c, nil
}

func (c *Client) Search(ctx context.Context, req api.SearchRequest) ([]api.Result, error) {
	endpoint := c.baseURL.ResolveReference(&url.URL{Path: "/search"})

	payload := tavilySearchRequest{
		Query:             req.Query,
		SearchDepth:       firstNonEmpty(req.Depth, c.params.SearchDepth),
		MaxResults:        firstPositive(req.MaxResults, c.params.MaxResults),
		Topic:             firstNonEmpty(req.Topic, c.params.Topic),
		IncludeAnswer:     req.IncludeAnswer || c.params.IncludeAnswer,
		IncludeRawContent: req.IncludeRaw || c.params.IncludeRawContent,
	}
	if tr := firstNonEmpty(req.TimeRange, c.params.TimeRange); tr != "" {
		payload.TimeRange = tr
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.masterKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("tavily returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	var tr tavilyResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return nil, fmt.Errorf("decode tavily JSON: %w", err)
	}

	results := make([]api.Result, 0, len(tr.Results)+1)
	if strings.TrimSpace(tr.Answer) != "" {
		results = append(results, api.Result{
			Title:   "Tavily Answer",
			URL:     firstResultURL(tr.Results),
			Snippet: strings.TrimSpace(tr.Answer),
			Source:  "tavily",
		})
	}
	for _, item := range tr.Results {
		link := strings.TrimSpace(item.URL)
		if link == "" {
			continue
		}
		snippet := strings.TrimSpace(item.Content)
		if snippet == "" {
			snippet = strings.TrimSpace(item.RawContent)
		}
		results = append(results, api.Result{
			Title:   strings.TrimSpace(item.Title),
			URL:     link,
			Snippet: snippet,
			Source:  "tavily",
		})
	}

	return results, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" {
			return v
		}
	}
	return ""
}

func firstPositive(values ...int) int {
	for _, v := range values {
		if v > 0 {
			return v
		}
	}
	return 0
}

func firstResultURL(results []tavilyResult) string {
	for _, r := range results {
		if u := strings.TrimSpace(r.URL); u != "" {
			return u
		}
	}
	return ""
}

type tavilySearchRequest struct {
	Query             string `json:"query"`
	SearchDepth       string `json:"search_depth"`
	MaxResults        int    `json:"max_results"`
	Topic             string `json:"topic"`
	TimeRange         string `json:"time_range,omitempty"`
	IncludeAnswer     bool   `json:"include_answer"`
	IncludeRawContent bool   `json:"include_raw_content"`
}

type tavilyResponse struct {
	Answer  string         `json:"answer"`
	Results []tavilyResult `json:"results"`
}

type tavilyResult struct {
	Title      string `json:"title"`
	URL        string `json:"url"`
	Content    string `json:"content"`
	RawContent string `json:"raw_content"`
}
