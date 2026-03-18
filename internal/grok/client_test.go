package grok

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"web-search/internal/api"
)

func TestNew_RequiresAPIKey(t *testing.T) {
	if _, err := New("", ""); err == nil {
		t.Fatalf("expected error")
	}
}

func TestClient_Search_MapsResponseAndOverridesModel(t *testing.T) {
	fixedNow := time.Date(2026, 3, 18, 9, 30, 0, 0, time.UTC)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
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
		var req chatCompletionRequest
		if err := json.Unmarshal(b, &req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Model != "grok-3" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"unexpected model"}`))
			return
		}
		if len(req.Messages) != 2 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if !strings.Contains(req.Messages[1].Content, "Current date and time: 2026-03-18 09:30:00 UTC") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"missing current time"}`))
			return
		}
		if !strings.Contains(req.Messages[1].Content, "You should focus on these platform: GitHub") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"missing platform hint"}`))
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"choices": [
				{"message": {"content": "# Latest Go\nSee [release notes](https://go.dev/doc/devel/release)."}}
			]
		}`))
	}))
	defer ts.Close()

	c, err := New("test-key", ts.URL, withNow(func() time.Time { return fixedNow }))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	results, err := c.Search(context.Background(), api.SearchRequest{
		Query:    "latest golang release",
		Platform: "GitHub",
		Model:    "grok-3",
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Title != "Latest Go" {
		t.Fatalf("unexpected title: %q", results[0].Title)
	}
	if results[0].URL != "https://go.dev/doc/devel/release" {
		t.Fatalf("unexpected url: %q", results[0].URL)
	}
	if results[0].Source != "grok" {
		t.Fatalf("unexpected source: %q", results[0].Source)
	}
}

func TestClient_Search_FallsBackWhenNoURLInContent(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Answer without links"}}]}`))
	}))
	defer ts.Close()

	c, err := New("test-key", ts.URL)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	results, err := c.Search(context.Background(), api.SearchRequest{Query: "plain answer"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].URL != defaultDisplayURL {
		t.Fatalf("unexpected fallback url: %q", results[0].URL)
	}
}
