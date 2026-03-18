package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"web-search/internal/api"
)

// Searcher abstracts the upstream search implementation (e.g. SearxNG).
type Searcher interface {
	Search(ctx context.Context, query string) ([]api.Result, error)
}

// New constructs the HTTP handler for the web-search server.
func New(searcher Searcher) http.Handler {
	s := &Server{searcher: searcher}

	mux := http.NewServeMux()
	mux.Handle("POST /search", s.withAuth(http.HandlerFunc(s.handleSearch)))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	return mux
}

type Server struct {
	searcher Searcher
}

func (s *Server) withAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimSpace(r.Header.Get("Authorization")) == "" {
			writeJSONError(w, http.StatusUnauthorized, "missing Authorization header")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	var req api.SearchRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	q := strings.TrimSpace(req.Query)
	if q == "" {
		writeJSONError(w, http.StatusBadRequest, "query is required")
		return
	}

	results, err := s.searcher.Search(r.Context(), q)
	if err != nil {
		// For this service, upstream failures should be surfaced as 502.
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
