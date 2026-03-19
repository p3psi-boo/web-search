package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/toon-format/toon-go"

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

type fakeReader struct {
	body    []byte
	err     error
	lastURL string
}

func (f *fakeReader) Read(ctx context.Context, targetURL string) ([]byte, error) {
	f.lastURL = targetURL
	return f.body, f.err
}

func TestSearch_Unauthorized(t *testing.T) {
	h := New(&fakeSearcher{}, &fakeSearcher{}, &fakeReader{})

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

func TestSearch_RejectsInvalidToken(t *testing.T) {
	h := New(&fakeSearcher{}, &fakeSearcher{}, &fakeReader{}, WithAllowedTokens([]string{"token-1"}))

	req := httptest.NewRequest(http.MethodPost, "/search/keyword", bytes.NewReader([]byte(`{"query":"golang"}`)))
	req.Header.Set("Authorization", "Bearer wrong-token")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected %d, got %d", http.StatusUnauthorized, rr.Code)
	}

	var er api.ErrorResponse
	_ = json.NewDecoder(rr.Body).Decode(&er)
	if er.Error != "invalid token" {
		t.Fatalf("expected invalid token error, got %q", er.Error)
	}
}

func TestSearch_AcceptsConfiguredBearerToken(t *testing.T) {
	fs := &fakeSearcher{results: []api.Result{{Title: "Go", URL: "https://go.dev"}}}
	h := New(fs, &fakeSearcher{}, &fakeReader{}, WithAllowedTokens([]string{"token-1"}))

	req := httptest.NewRequest(http.MethodPost, "/search/keyword", bytes.NewReader([]byte(`{"query":"golang"}`)))
	req.Header.Set("Authorization", "Bearer token-1")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d body=%s", http.StatusOK, rr.Code, rr.Body.String())
	}
	if fs.lastReq.Query != "golang" {
		t.Fatalf("expected query propagated, got %q", fs.lastReq.Query)
	}
}

func TestSearch_Unauthorized_TOON(t *testing.T) {
	h := New(&fakeSearcher{}, &fakeSearcher{}, &fakeReader{})

	req := httptest.NewRequest(http.MethodPost, "/search/keyword", bytes.NewReader([]byte("query: golang\n")))
	req.Header.Set("Content-Type", api.ContentTypeTOON)
	req.Header.Set("Accept", api.ContentTypeTOON)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected %d, got %d", http.StatusUnauthorized, rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.HasPrefix(ct, api.ContentTypeTOON) {
		t.Fatalf("expected TOON content type, got %q", ct)
	}

	var er api.ErrorResponse
	if err := toon.Unmarshal(rr.Body.Bytes(), &er); err != nil {
		t.Fatalf("decode TOON error: %v", err)
	}
	if er.Error == "" {
		t.Fatalf("expected non-empty error message")
	}
}

func TestRead_Unauthorized(t *testing.T) {
	h := New(&fakeSearcher{}, &fakeSearcher{}, &fakeReader{})

	req := httptest.NewRequest(http.MethodGet, "/read?url=https://example.com", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected %d, got %d", http.StatusUnauthorized, rr.Code)
	}
}

func TestSearch_BadJSON(t *testing.T) {
	h := New(&fakeSearcher{}, &fakeSearcher{}, &fakeReader{})

	req := httptest.NewRequest(http.MethodPost, "/search/keyword", bytes.NewReader([]byte(`not-json`)))
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected %d, got %d", http.StatusBadRequest, rr.Code)
	}
}

func TestSearch_RejectsInvalidMode(t *testing.T) {
	h := New(&fakeSearcher{}, &fakeSearcher{}, &fakeReader{})

	req := httptest.NewRequest(http.MethodPost, "/search/keyword", bytes.NewReader([]byte(`{"query":"golang","mode":"weird"}`)))
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected %d, got %d", http.StatusBadRequest, rr.Code)
	}
}

func TestSearch_EmptyQuery(t *testing.T) {
	h := New(&fakeSearcher{}, &fakeSearcher{}, &fakeReader{})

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
	h := New(fs, nil, &fakeReader{})

	req := httptest.NewRequest(http.MethodPost, "/search/keyword", bytes.NewReader([]byte(`{"query":"golang","mode":"fast","depth":"advanced","max_results":7,"topic":"news","time_range":"week","include_answer":true,"include_raw":true}`)))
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
	if fs.lastReq.Mode != "fast" || fs.lastReq.Depth != "advanced" || fs.lastReq.MaxResults != 7 || fs.lastReq.Topic != "news" || fs.lastReq.TimeRange != "week" {
		t.Fatalf("expected keyword options propagated, got %#v", fs.lastReq)
	}
	if !fs.lastReq.IncludeAnswer || !fs.lastReq.IncludeRaw {
		t.Fatalf("expected keyword booleans propagated, got %#v", fs.lastReq)
	}
}

func TestKeywordSearch_TOONRequestAndResponse(t *testing.T) {
	fs := &fakeSearcher{results: []api.Result{{Title: "Go", URL: "https://go.dev", Snippet: "The Go programming language", Source: "toon"}}}
	h := New(fs, nil, &fakeReader{})

	body, err := toon.Marshal(api.SearchRequest{
		Query:         "golang",
		Mode:          "fast",
		Depth:         "advanced",
		MaxResults:    7,
		Topic:         "news",
		TimeRange:     "week",
		IncludeAnswer: true,
		IncludeRaw:    true,
	})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/search/keyword", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer dummy")
	req.Header.Set("Content-Type", api.ContentTypeTOON)
	req.Header.Set("Accept", api.ContentTypeTOON)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d body=%s", http.StatusOK, rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); !strings.HasPrefix(ct, api.ContentTypeTOON) {
		t.Fatalf("expected TOON content type, got %q", ct)
	}
	if fs.lastReq.Query != "golang" {
		t.Fatalf("expected query propagated, got %q", fs.lastReq.Query)
	}
	if fs.lastReq.Mode != "fast" || fs.lastReq.Depth != "advanced" || fs.lastReq.MaxResults != 7 || fs.lastReq.Topic != "news" || fs.lastReq.TimeRange != "week" {
		t.Fatalf("expected keyword options propagated, got %#v", fs.lastReq)
	}
	if !fs.lastReq.IncludeAnswer || !fs.lastReq.IncludeRaw {
		t.Fatalf("expected keyword booleans propagated, got %#v", fs.lastReq)
	}

	var sr api.SearchResponse
	if err := toon.Unmarshal(rr.Body.Bytes(), &sr); err != nil {
		t.Fatalf("decode TOON response: %v", err)
	}
	if len(sr.Results) != 1 || sr.Results[0].URL != "https://go.dev" {
		t.Fatalf("unexpected TOON response: %#v", sr)
	}
}

func TestRead_OK(t *testing.T) {
	fr := &fakeReader{body: []byte("# hello\n")}
	h := New(&fakeSearcher{}, &fakeSearcher{}, fr)

	req := httptest.NewRequest(http.MethodGet, "/read?url=https://example.com/post", nil)
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d body=%s", http.StatusOK, rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("expected text/plain content type, got %q", ct)
	}
	if fr.lastURL != "https://example.com/post" {
		t.Fatalf("expected url propagated, got %q", fr.lastURL)
	}
	if rr.Body.String() != "# hello\n" {
		t.Fatalf("unexpected body: %q", rr.Body.String())
	}
}

func TestRead_EmptyURL(t *testing.T) {
	h := New(&fakeSearcher{}, &fakeSearcher{}, &fakeReader{})

	req := httptest.NewRequest(http.MethodGet, "/read", nil)
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected %d, got %d", http.StatusBadRequest, rr.Code)
	}
}

func TestRead_UpstreamFailure(t *testing.T) {
	fr := &fakeReader{err: errors.New("boom")}
	h := New(&fakeSearcher{}, &fakeSearcher{}, fr)

	req := httptest.NewRequest(http.MethodGet, "/read?url=https://example.com/post", nil)
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadGateway {
		t.Fatalf("expected %d, got %d", http.StatusBadGateway, rr.Code)
	}
}

func TestSemanticSearch_OK(t *testing.T) {
	fs := &fakeSearcher{results: []api.Result{{Title: "Go", URL: "https://go.dev", Snippet: "Summary", Source: "grok"}}}
	h := New(nil, fs, &fakeReader{})

	req := httptest.NewRequest(http.MethodPost, "/search/semantic", bytes.NewReader([]byte(`{"query":"golang","mode":"full","platform":"GitHub","model":"grok-4"}`)))
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d body=%s", http.StatusOK, rr.Code, rr.Body.String())
	}
	if fs.lastReq.Query != "golang" {
		t.Fatalf("expected query propagated, got %q", fs.lastReq.Query)
	}
	if fs.lastReq.Mode != "full" {
		t.Fatalf("expected mode propagated, got %q", fs.lastReq.Mode)
	}
	if fs.lastReq.Platform != "GitHub" {
		t.Fatalf("expected platform propagated, got %q", fs.lastReq.Platform)
	}
	if fs.lastReq.Model != "grok-4" {
		t.Fatalf("expected model propagated, got %q", fs.lastReq.Model)
	}
}

func TestSemanticSearch_NotConfigured(t *testing.T) {
	h := New(&fakeSearcher{}, nil, &fakeReader{})

	req := httptest.NewRequest(http.MethodPost, "/search/semantic", bytes.NewReader([]byte(`{"query":"golang"}`)))
	req.Header.Set("Authorization", "Bearer dummy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected %d, got %d", http.StatusServiceUnavailable, rr.Code)
	}
}
