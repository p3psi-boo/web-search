package reader

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strings"
	"time"
)

const defaultTimeout = 30 * time.Second

var defaultBaseURLs = []string{
	"https://r.jina.ai/",
	"https://markdown.new/",
	"https://defuddle.md/",
}

// Client fetches markdown/plain text from a remote URL through one of the
// supported reader backends.
type Client struct {
	baseURLs   []string
	httpClient *http.Client
	choose     func(int) int
}

type Option func(*Client)

func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.httpClient.Timeout = d
		}
	}
}

func WithBaseURLs(baseURLs ...string) Option {
	return func(c *Client) {
		cleaned := make([]string, 0, len(baseURLs))
		for _, baseURL := range baseURLs {
			baseURL = strings.TrimSpace(baseURL)
			if baseURL == "" {
				continue
			}
			if !strings.HasSuffix(baseURL, "/") {
				baseURL += "/"
			}
			cleaned = append(cleaned, baseURL)
		}
		if len(cleaned) > 0 {
			c.baseURLs = cleaned
		}
	}
}

func WithChooser(fn func(int) int) Option {
	return func(c *Client) {
		if fn != nil {
			c.choose = fn
		}
	}
}

func New(opts ...Option) *Client {
	c := &Client{
		baseURLs: append([]string(nil), defaultBaseURLs...),
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
		choose: rand.Intn,
	}
	for _, opt := range opts {
		opt(c)
	}
	if len(c.baseURLs) == 0 {
		c.baseURLs = append([]string(nil), defaultBaseURLs...)
	}
	if c.httpClient.Timeout <= 0 {
		c.httpClient.Timeout = defaultTimeout
	}
	if c.choose == nil {
		c.choose = rand.Intn
	}
	return c
}

func (c *Client) Read(ctx context.Context, targetURL string) ([]byte, error) {
	targetURL, err := normalizeTargetURL(targetURL)
	if err != nil {
		return nil, err
	}

	var lastErr error
	for _, baseURL := range c.providerOrder() {
		body, err := c.readWithBaseURL(ctx, baseURL, targetURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("no reader providers configured")
}

func (c *Client) providerOrder() []string {
	if len(c.baseURLs) == 0 {
		return nil
	}
	start := c.choose(len(c.baseURLs))
	if start < 0 {
		start = 0
	}
	start = start % len(c.baseURLs)
	order := make([]string, 0, len(c.baseURLs))
	for i := 0; i < len(c.baseURLs); i++ {
		order = append(order, c.baseURLs[(start+i)%len(c.baseURLs)])
	}
	return order
}

func (c *Client) readWithBaseURL(ctx context.Context, baseURL, targetURL string) ([]byte, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Accept", "text/markdown, text/plain; q=0.9, */*; q=0.1")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("read via %s: %w", strings.TrimRight(baseURL, "/"), err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("read via %s returned %d: %s", strings.TrimRight(baseURL, "/"), resp.StatusCode, strings.TrimSpace(string(b)))
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}
	return b, nil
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
