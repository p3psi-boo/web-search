package multisearch

import (
	"context"
	"errors"
	"testing"

	"web-search/internal/api"
)

type fakeSearcher struct {
	results []api.Result
	err     error
	lastReq api.SearchRequest
}

func (f *fakeSearcher) Search(ctx context.Context, req api.SearchRequest) ([]api.Result, error) {
	f.lastReq = req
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

	got, err := m.Search(context.Background(), api.SearchRequest{Query: "q", Platform: "GitHub", Model: "grok-4"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 result, got %d", len(got))
	}
	if first.lastReq.Platform != "GitHub" || second.lastReq.Model != "grok-4" {
		t.Fatalf("expected request propagated to all searchers")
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

	got, err := m.Search(context.Background(), api.SearchRequest{Query: "q"})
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
