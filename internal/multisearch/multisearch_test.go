package multisearch

import (
	"context"
	"errors"
	"testing"
	"time"

	"web-search/internal/api"
)

type fakeSearcher struct {
	results []api.Result
	err     error
	lastReq api.SearchRequest
	delay   time.Duration
}

func (f *fakeSearcher) Search(ctx context.Context, req api.SearchRequest) ([]api.Result, error) {
	f.lastReq = req
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return f.results, f.err
}

func TestNew_RequiresSearcher(t *testing.T) {
	if _, err := New(nil); err == nil {
		t.Fatalf("expected error")
	}
}

func TestMulti_ReturnsPartialResults(t *testing.T) {
	first := &fakeSearcher{results: []api.Result{{Title: "A", URL: "https://example.com/a", Source: "one"}}}
	second := &fakeSearcher{err: errors.New("boom")}
	m, err := New([]Searcher{first, second})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	got, err := m.Search(context.Background(), api.SearchRequest{Query: "q", Mode: "full", Platform: "GitHub", Model: "grok-4"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 result, got %d", len(got))
	}
	if first.lastReq.Platform != "GitHub" || second.lastReq.Model != "grok-4" || first.lastReq.Mode != "full" {
		t.Fatalf("expected request propagated to all searchers")
	}
}

func TestMulti_FastReturnsFirstSuccess(t *testing.T) {
	slow := &fakeSearcher{delay: 120 * time.Millisecond, results: []api.Result{{Title: "slow", URL: "https://example.com/slow", Source: "slow"}}}
	fast := &fakeSearcher{delay: 10 * time.Millisecond, results: []api.Result{{Title: "fast", URL: "https://example.com/fast", Source: "fast"}}}
	m, err := New([]Searcher{slow, fast})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	start := time.Now()
	got, err := m.Search(context.Background(), api.SearchRequest{Query: "q", Mode: "fast"})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if elapsed >= 100*time.Millisecond {
		t.Fatalf("expected fast mode to return early, took %v", elapsed)
	}
	if len(got) != 1 || got[0].Source != "fast" {
		t.Fatalf("expected first successful result, got %#v", got)
	}
}

func TestMulti_AllFail(t *testing.T) {
	m, err := New([]Searcher{
		&fakeSearcher{err: errors.New("a")},
		&fakeSearcher{err: errors.New("b")},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = m.Search(context.Background(), api.SearchRequest{Query: "q"})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestMulti_DedupesByURL(t *testing.T) {
	m, err := New([]Searcher{
		&fakeSearcher{results: []api.Result{{Title: "A", URL: "https://example.com/a?utm_source=x", Snippet: "s1", Source: "one"}}},
		&fakeSearcher{results: []api.Result{{Title: "A2", URL: "https://example.com/a", Snippet: "s2", Source: "two"}}},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	got, err := m.Search(context.Background(), api.SearchRequest{Query: "q", Mode: "full"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 result, got %d", len(got))
	}
	if got[0].URL == "" {
		t.Fatalf("expected url")
	}
	if got[0].Snippet == "" {
		t.Fatalf("expected snippet")
	}
}

func TestMulti_FullWaitsForAllProviders(t *testing.T) {
	slow := &fakeSearcher{delay: 40 * time.Millisecond, results: []api.Result{{URL: "https://example.com/slow", Source: "slow"}}}
	fast := &fakeSearcher{delay: 5 * time.Millisecond, results: []api.Result{{URL: "https://example.com/fast", Source: "fast"}}}
	m, err := New([]Searcher{slow, fast})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	start := time.Now()
	got, err := m.Search(context.Background(), api.SearchRequest{Query: "q", Mode: "full"})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if elapsed < 35*time.Millisecond {
		t.Fatalf("expected full mode to wait for all providers, took %v", elapsed)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 results, got %d", len(got))
	}
}

func TestMulti_MaxResults(t *testing.T) {
	m, err := New([]Searcher{
		&fakeSearcher{results: []api.Result{{URL: "https://example.com/1"}, {URL: "https://example.com/2"}}},
	}, WithMaxResults(1))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	got, err := m.Search(context.Background(), api.SearchRequest{Query: "q"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 result, got %d", len(got))
	}
}
