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

	lastReq api.SearchRequest
}

func (f *fakeSearcher) Search(ctx context.Context, req api.SearchRequest) ([]api.Result, error) {
	f.lastReq = req
	return f.results, f.err
}

func TestSearch_Unauthorized(t *testing.T) {
	h := New(&fakeSearcher{}, &fakeSearcher{})

	req := httptest.NewRequest(http.MethodPost, "/search/keyword", bytes.NewReader([]byte(`{"query":"golang"}`)))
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
	h := New(&fakeSearcher{}, &fakeSearcher{})

	req := httptest.NewRequest(http.MethodPost, "/search/keyword", bytes.NewReader([]byte(`not-json`)))
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected %d, got %d", http.StatusBadRequest, rr.Code)
	}
}

func TestSearch_EmptyQuery(t *testing.T) {
	h := New(&fakeSearcher{}, &fakeSearcher{})

	req := httptest.NewRequest(http.MethodPost, "/search/keyword", bytes.NewReader([]byte(`{"query":"  "}`)))
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected %d, got %d", http.StatusBadRequest, rr.Code)
	}
}

func TestKeywordSearch_OK(t *testing.T) {
	fs := &fakeSearcher{results: []api.Result{{Title: "Go", URL: "https://go.dev", Snippet: "The Go programming language", Source: "searxng"}}}
	h := New(fs, nil)

	req := httptest.NewRequest(http.MethodPost, "/search/keyword", bytes.NewReader([]byte(`{"query":"golang"}`)))
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d body=%s", http.StatusOK, rr.Code, rr.Body.String())
	}

	var sr api.SearchResponse
	if err := json.NewDecoder(rr.Body).Decode(&sr); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(sr.Results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(sr.Results))
	}
	if fs.lastReq.Query != "golang" {
		t.Fatalf("expected query propagated, got %q", fs.lastReq.Query)
	}
}

func TestSemanticSearch_OK(t *testing.T) {
	fs := &fakeSearcher{results: []api.Result{{Title: "Go", URL: "https://go.dev", Snippet: "Summary", Source: "grok"}}}
	h := New(nil, fs)

	req := httptest.NewRequest(http.MethodPost, "/search/semantic", bytes.NewReader([]byte(`{"query":"golang","platform":"GitHub","model":"grok-4"}`)))
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d body=%s", http.StatusOK, rr.Code, rr.Body.String())
	}
	if fs.lastReq.Query != "golang" {
		t.Fatalf("expected query propagated, got %q", fs.lastReq.Query)
	}
	if fs.lastReq.Platform != "GitHub" {
		t.Fatalf("expected platform propagated, got %q", fs.lastReq.Platform)
	}
	if fs.lastReq.Model != "grok-4" {
		t.Fatalf("expected model propagated, got %q", fs.lastReq.Model)
	}
}

func TestSemanticSearch_NotConfigured(t *testing.T) {
	h := New(&fakeSearcher{}, nil)

	req := httptest.NewRequest(http.MethodPost, "/search/semantic", bytes.NewReader([]byte(`{"query":"golang"}`)))
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected %d, got %d", http.StatusServiceUnavailable, rr.Code)
	}
}
