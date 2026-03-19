package ollama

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

func TestNew_RequiresAPIKey(t *testing.T) {
	if _, err := New("", ""); err == nil {
		t.Fatalf("expected error")
	}
}

func TestClient_Search_MapsResults(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/web_search" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		b, _ := io.ReadAll(r.Body)
		var req ollamaSearchRequest
		if err := json.Unmarshal(b, &req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Query != "golang" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.MaxResults != 7 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"results": [
				{"title":"The Go Programming Language","url":"https://go.dev","content":"Official site"}
			]
		}`))
	}))
	defer ts.Close()

	c, err := New("test-key", ts.URL, WithParams(Params{MaxResults: 5}))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	results, err := c.Search(context.Background(), api.SearchRequest{Query: "golang", MaxResults: 7})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].URL != "https://go.dev" {
		t.Fatalf("unexpected url: %q", results[0].URL)
	}
	if results[0].Source != "ollama" {
		t.Fatalf("unexpected source: %q", results[0].Source)
	}
}

func TestClient_Search_UsesConfigMaxResultsWhenRequestOmitsIt(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req ollamaSearchRequest
		if err := json.Unmarshal(b, &req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.MaxResults != 6 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"results": []}`))
	}))
	defer ts.Close()

	c, err := New("test-key", ts.URL, WithParams(Params{MaxResults: 6}))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := c.Search(context.Background(), api.SearchRequest{Query: "golang"}); err != nil {
		t.Fatalf("Search: %v", err)
	}
}
