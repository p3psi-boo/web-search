package metaso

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

// Client calls the Metaso search API and normalizes results.
//
// API docs are not embedded in this repo; this implementation follows the public
// /api/v1/search HTTP interface as used by the curl example.
type Client struct {
	baseURL    *url.URL
	apiKey     string
	httpClient *http.Client
	params     Params
}

// Params controls the Metaso search request payload.
//
// Defaults are:
//   - Scope: webpage
//   - Size: 10
//   - IncludeSummary: false
//   - IncludeRawContent: false
//   - ConciseSnippet: false
//
// Note: "q" (query) is supplied per-request.
type Params struct {
	Scope             string
	IncludeSummary    bool
	Size              int
	IncludeRawContent bool
	ConciseSnippet    bool
}

func DefaultParams() Params {
	return Params{
		Scope:             "webpage",
		IncludeSummary:    false,
		Size:              10,
		IncludeRawContent: false,
		ConciseSnippet:    false,
	}
}

type Option func(*Client)

func WithParams(p Params) Option {
	return func(c *Client) {
		if strings.TrimSpace(p.Scope) != "" {
			c.params.Scope = strings.TrimSpace(p.Scope)
		}
		if p.Size > 0 {
			c.params.Size = p.Size
		}
		c.params.IncludeSummary = p.IncludeSummary
		c.params.IncludeRawContent = p.IncludeRawContent
		c.params.ConciseSnippet = p.ConciseSnippet
	}
}

func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.httpClient.Timeout = d
		}
	}
}

// New creates a Metaso client.
//
// apiKey is required.
// baseURL may be empty, in which case https://metaso.cn is used.
func New(apiKey, baseURL string, opts ...Option) (*Client, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, fmt.Errorf("metaso api key is required")
	}

	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = "https://metaso.cn"
	}

	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse metaso base URL: %w", err)
	}

	c := &Client{
		baseURL: u,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
		},
		params: DefaultParams(),
	}
	for _, opt := range opts {
		opt(c)
	}
	// Ensure defaults if user passed zero values.
	if strings.TrimSpace(c.params.Scope) == "" {
		c.params.Scope = "webpage"
	}
	if c.params.Size <= 0 {
		c.params.Size = 10
	}

	return c, nil
}

func (c *Client) Search(ctx context.Context, req api.SearchRequest) ([]api.Result, error) {
	endpoint := c.baseURL.ResolveReference(&url.URL{Path: "/api/v1/search"})

	payload := metasoSearchRequest{
		Q:                 req.Query,
		Scope:             c.params.Scope,
		IncludeSummary:    c.params.IncludeSummary,
		Size:              c.params.Size,
		IncludeRawContent: c.params.IncludeRawContent,
		ConciseSnippet:    c.params.ConciseSnippet,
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
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("metaso returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	var mr metasoResponse
	if err := json.NewDecoder(resp.Body).Decode(&mr); err != nil {
		return nil, fmt.Errorf("decode metaso JSON: %w", err)
	}

	results := make([]api.Result, 0, len(mr.Webpages))
	for _, wp := range mr.Webpages {
		link := strings.TrimSpace(wp.Link)
		if link == "" {
			continue
		}
		results = append(results, api.Result{
			Title:   strings.TrimSpace(wp.Title),
			URL:     link,
			Snippet: strings.TrimSpace(wp.Snippet),
			Source:  "metaso",
		})
	}

	return results, nil
}

// --- Minimal request/response schema ---

type metasoSearchRequest struct {
	Q                 string `json:"q"`
	Scope             string `json:"scope"`
	IncludeSummary    bool   `json:"includeSummary"`
	Size              int    `json:"size"`
	IncludeRawContent bool   `json:"includeRawContent"`
	ConciseSnippet    bool   `json:"conciseSnippet"`
}

type metasoResponse struct {
	Webpages []metasoWebpage `json:"webpages"`
}

type metasoWebpage struct {
	Title   string `json:"title"`
	Link    string `json:"link"`
	Snippet string `json:"snippet"`
}
