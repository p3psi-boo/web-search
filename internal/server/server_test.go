package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"web-search/internal/api"
)

type fakeSearcher struct {
	results []api.Result
	err     error

	lastQuery string
}

func (f *fakeSearcher) Search(ctx context.Context, query string) ([]api.Result, error) {
	f.lastQuery = query
	return f.results, f.err
}

func TestSearch_Unauthorized(t *testing.T) {
	h := New(&fakeSearcher{})

	req := httptest.NewRequest(http.MethodPost, "/search", bytes.NewReader([]byte(`{"query":"golang"}`)))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected %d, got %d", http.StatusUnauthorized, rr.Code)
	}

	var er api.ErrorResponse
	_ = json.NewDecoder(rr.Body).Decode(&er)
	if er.Error == "" {
		t.Fatalf("expected non-empty error message")
	}
}

func TestSearch_BadJSON(t *testing.T) {
	h := New(&fakeSearcher{})

	req := httptest.NewRequest(http.MethodPost, "/search", bytes.NewReader([]byte(`not-json`)))
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected %d, got %d", http.StatusBadRequest, rr.Code)
	}
}

func TestSearch_EmptyQuery(t *testing.T) {
	h := New(&fakeSearcher{})

	req := httptest.NewRequest(http.MethodPost, "/search", bytes.NewReader([]byte(`{"query":"  "}`)))
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected %d, got %d", http.StatusBadRequest, rr.Code)
	}
}

func TestSearch_OK(t *testing.T) {
	fs := &fakeSearcher{results: []api.Result{{Title: "Go", URL: "https://go.dev", Snippet: "The Go programming language", Source: "searxng"}}}
	h := New(fs)

	req := httptest.NewRequest(http.MethodPost, "/search", bytes.NewReader([]byte(`{"query":"golang"}`)))
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d body=%s", http.StatusOK, rr.Code, rr.Body.String())
	}

	if ct := rr.Header().Get("Content-Type"); ct == "" {
		t.Fatalf("expected Content-Type")
	}

	var sr api.SearchResponse
	if err := json.NewDecoder(rr.Body).Decode(&sr); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(sr.Results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(sr.Results))
	}
	if fs.lastQuery != "golang" {
		t.Fatalf("expected query propagated, got %q", fs.lastQuery)
	}
}
