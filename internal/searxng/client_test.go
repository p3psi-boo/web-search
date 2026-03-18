package searxng

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"web-search/internal/api"
)

func TestNew_RequiresBaseURL(t *testing.T) {
	if _, err := New(""); err == nil {
		t.Fatalf("expected error")
	}
}

func TestClient_Search_MapsResults(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		q := r.URL.Query().Get("q")
		if q != "golang" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("format") != "json" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"results": [
				{"title":"The Go Programming Language","url":"https://go.dev","content":"Official site","engine":"duckduckgo"}
			]
		}`))
	}))
	defer ts.Close()

	c, err := New(ts.URL)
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
	if results[0].URL != "https://go.dev" {
		t.Fatalf("unexpected url: %q", results[0].URL)
	}
	if results[0].Source != "duckduckgo" {
		t.Fatalf("unexpected source: %q", results[0].Source)
	}
}
