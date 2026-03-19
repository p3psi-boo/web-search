package tavily

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"web-search/internal/api"
)

func TestNew_RequiresMasterKey(t *testing.T) {
	if _, err := New("", ""); err == nil {
		t.Fatalf("expected error")
	}
}

func TestClient_Search_MapsResultsAndOverridesParams(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tavily-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		b, _ := io.ReadAll(r.Body)
		var req tavilySearchRequest
		if err := json.Unmarshal(b, &req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Query != "AI news" || req.SearchDepth != "advanced" || req.MaxResults != 7 || req.Topic != "news" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"unexpected request payload"}`))
			return
		}
		if req.TimeRange != "week" || !req.IncludeAnswer || !req.IncludeRawContent {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"missing optional payload fields"}`))
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"answer": "Weekly AI roundup",
			"results": [
				{"title":"Story 1","url":"https://example.com/1","content":"summary 1","raw_content":"raw 1"},
				{"title":"Story 2","url":"https://example.com/2","content":"","raw_content":"raw 2"}
			]
		}`))
	}))
	defer ts.Close()

	c, err := New("tavily-key", ts.URL)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	results, err := c.Search(context.Background(), api.SearchRequest{
		Query:         "AI news",
		Depth:         "advanced",
		MaxResults:    7,
		Topic:         "news",
		TimeRange:     "week",
		IncludeAnswer: true,
		IncludeRaw:    true,
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}
	if results[0].Title != "Tavily Answer" || results[0].URL != "https://example.com/1" {
		t.Fatalf("unexpected synthesized answer result: %#v", results[0])
	}
	if results[1].Source != "tavily" {
		t.Fatalf("unexpected source: %q", results[1].Source)
	}
	if results[2].Snippet != "raw 2" {
		t.Fatalf("expected raw content fallback, got %q", results[2].Snippet)
	}
}

func TestClient_Search_UsesConfiguredDefaults(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req tavilySearchRequest
		if err := json.Unmarshal(b, &req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.SearchDepth != "basic" || req.MaxResults != 5 || req.Topic != "general" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"defaults not applied"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"title":"t","url":"https://example.com","content":"c"}]}`))
	}))
	defer ts.Close()

	c, err := New("tavily-key", ts.URL)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	results, err := c.Search(context.Background(), api.SearchRequest{Query: "golang"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
}
