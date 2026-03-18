package metaso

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
		if r.URL.Path != "/api/v1/search" {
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
		var req metasoSearchRequest
		if err := json.Unmarshal(b, &req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Q != "golang" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Scope != "webpage" || req.Size != 10 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"credits": 1,
			"webpages": [
				{"title":"The Go Programming Language","link":"https://go.dev","snippet":"Official site","position":1}
			]
		}`))
	}))
	defer ts.Close()

	c, err := New("test-key", ts.URL)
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
	if results[0].Source != "metaso" {
		t.Fatalf("unexpected source: %q", results[0].Source)
	}
}
