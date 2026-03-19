package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"web-search/internal/api"
)

// Searcher abstracts the upstream search implementation (e.g. SearxNG).
type Searcher interface {
	Search(ctx context.Context, req api.SearchRequest) ([]api.Result, error)
}

type Option func(*Server)

func WithAuthRequired(required bool) Option {
	return func(s *Server) { s.requireAuthHeader = required }
}

// New constructs the HTTP handler for the web-search server.
func New(keywordSearcher, semanticSearcher Searcher, opts ...Option) http.Handler {
	s := &Server{
		keywordSearcher:   keywordSearcher,
		semanticSearcher:  semanticSearcher,
		requireAuthHeader: true,
	}
	for _, opt := range opts {
		opt(s)
	}

	mux := http.NewServeMux()
	mux.Handle("POST /search/keyword", s.wrapAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.handleSearch(w, r, "keyword", s.keywordSearcher)
	})))
	mux.Handle("POST /search/semantic", s.wrapAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.handleSearch(w, r, "semantic", s.semanticSearcher)
	})))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	return mux
}

type Server struct {
	keywordSearcher   Searcher
	semanticSearcher  Searcher
	requireAuthHeader bool
}

func (s *Server) wrapAuth(next http.Handler) http.Handler {
	if !s.requireAuthHeader {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimSpace(r.Header.Get("Authorization")) == "" {
			writeJSONError(w, http.StatusUnauthorized, "missing Authorization header")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request, mode string, searcher Searcher) {
	if searcher == nil {
		writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("%s search is not configured", mode))
		return
	}

	var req api.SearchRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	req.Query = strings.TrimSpace(req.Query)
	if req.Query == "" {
		writeJSONError(w, http.StatusBadRequest, "query is required")
		return
	}
	if req.Mode != "" {
		req.Mode = strings.ToLower(strings.TrimSpace(req.Mode))
		if req.Mode != "fast" && req.Mode != "full" {
			writeJSONError(w, http.StatusBadRequest, "mode must be fast or full")
			return
		}
	}
	if req.Platform != "" {
		req.Platform = strings.TrimSpace(req.Platform)
	}
	if req.Model != "" {
		req.Model = strings.TrimSpace(req.Model)
	}
	if req.Depth != "" {
		req.Depth = strings.TrimSpace(req.Depth)
	}
	if req.Topic != "" {
		req.Topic = strings.TrimSpace(req.Topic)
	}
	if req.TimeRange != "" {
		req.TimeRange = strings.TrimSpace(req.TimeRange)
	}

	results, err := searcher.Search(r.Context(), req)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			writeJSONError(w, http.StatusBadGateway, "upstream request canceled")
			return
		}
		writeJSONError(w, http.StatusBadGateway, "upstream search failed")
		return
	}

	writeJSON(w, http.StatusOK, api.SearchResponse{Results: results})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, api.ErrorResponse{Error: msg})
}
