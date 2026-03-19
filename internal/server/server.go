package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/toon-format/toon-go"

	"web-search/internal/api"
)

// Searcher abstracts the upstream search implementation (e.g. SearxNG).
type Searcher interface {
	Search(ctx context.Context, req api.SearchRequest) ([]api.Result, error)
}

// Reader fetches markdown/plain text for a target URL.
type Reader interface {
	Read(ctx context.Context, targetURL string) ([]byte, error)
}

type Option func(*Server)

func WithAuthRequired(required bool) Option {
	return func(s *Server) { s.requireAuthHeader = required }
}

func WithAllowedTokens(tokens []string) Option {
	copied := append([]string(nil), tokens...)
	return func(s *Server) { s.allowedTokens = copied }
}

// New constructs the HTTP handler for the web-search server.
func New(keywordSearcher, semanticSearcher Searcher, reader Reader, opts ...Option) http.Handler {
	s := &Server{
		keywordSearcher:   keywordSearcher,
		semanticSearcher:  semanticSearcher,
		reader:            reader,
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
	mux.Handle("GET /read", s.wrapAuth(http.HandlerFunc(s.handleRead)))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	return mux
}

type Server struct {
	keywordSearcher   Searcher
	semanticSearcher  Searcher
	reader            Reader
	requireAuthHeader bool
	allowedTokens     []string
}

func (s *Server) wrapAuth(next http.Handler) http.Handler {
	if !s.requireAuthHeader {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authValue := strings.TrimSpace(r.Header.Get("Authorization"))
		if authValue == "" {
			writeError(w, r, requestMode(r), http.StatusUnauthorized, "missing Authorization header")
			return
		}
		if len(s.allowedTokens) == 0 {
			next.ServeHTTP(w, r)
			return
		}

		token, err := parseAuthorizationToken(authValue)
		if err != nil {
			writeError(w, r, requestMode(r), http.StatusUnauthorized, err.Error())
			return
		}
		if !matchesAllowedToken(token, s.allowedTokens) {
			writeError(w, r, requestMode(r), http.StatusUnauthorized, "invalid token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func parseAuthorizationToken(v string) (string, error) {
	parts := strings.Fields(strings.TrimSpace(v))
	switch len(parts) {
	case 0:
		return "", fmt.Errorf("missing Authorization header")
	case 1:
		return parts[0], nil
	case 2:
		if strings.EqualFold(parts[0], "Bearer") {
			return parts[1], nil
		}
	}
	return "", fmt.Errorf("invalid Authorization header")
}

func matchesAllowedToken(token string, allowed []string) bool {
	for _, candidate := range allowed {
		if subtle.ConstantTimeCompare([]byte(token), []byte(candidate)) == 1 {
			return true
		}
	}
	return false
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request, mode string, searcher Searcher) {
	if searcher == nil {
		writeError(w, r, mode, http.StatusServiceUnavailable, fmt.Sprintf("%s search is not configured", mode))
		return
	}

	var req api.SearchRequest
	if err := decodeSearchRequest(r, mode, &req); err != nil {
		writeError(w, r, mode, http.StatusBadRequest, err.Error())
		return
	}

	req.Query = strings.TrimSpace(req.Query)
	if req.Query == "" {
		writeError(w, r, mode, http.StatusBadRequest, "query is required")
		return
	}
	if req.Mode != "" {
		req.Mode = strings.ToLower(strings.TrimSpace(req.Mode))
		if req.Mode != "fast" && req.Mode != "full" {
			writeError(w, r, mode, http.StatusBadRequest, "mode must be fast or full")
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
			writeError(w, r, mode, http.StatusBadGateway, "upstream request canceled")
			return
		}
		writeError(w, r, mode, http.StatusBadGateway, "upstream search failed")
		return
	}

	writeResponse(w, r, mode, http.StatusOK, api.SearchResponse{Results: results})
}

func (s *Server) handleRead(w http.ResponseWriter, r *http.Request) {
	if s.reader == nil {
		writeError(w, r, "read", http.StatusServiceUnavailable, "read is not configured")
		return
	}

	targetURL := strings.TrimSpace(r.URL.Query().Get("url"))
	if targetURL == "" {
		writeError(w, r, "read", http.StatusBadRequest, "url is required")
		return
	}

	body, err := s.reader.Read(r.Context(), targetURL)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			writeError(w, r, "read", http.StatusBadGateway, "upstream request canceled")
			return
		}
		writeError(w, r, "read", http.StatusBadGateway, "upstream read failed")
		return
	}

	writeText(w, http.StatusOK, body)
}

func decodeSearchRequest(r *http.Request, mode string, req *api.SearchRequest) error {
	if wantsTOON(r, mode) && isTOONContentType(r.Header.Get("Content-Type")) {
		b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			return fmt.Errorf("read request body: %w", err)
		}
		if err := toon.Unmarshal(b, req); err != nil {
			return fmt.Errorf("invalid TOON body")
		}
		return nil
	}

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(req); err != nil {
		return fmt.Errorf("invalid JSON body")
	}
	return nil
}

func writeResponse(w http.ResponseWriter, r *http.Request, mode string, status int, v any) {
	if wantsTOON(r, mode) {
		writeTOON(w, status, v)
		return
	}
	writeJSON(w, status, v)
}

func writeError(w http.ResponseWriter, r *http.Request, mode string, status int, msg string) {
	writeResponse(w, r, mode, status, api.ErrorResponse{Error: msg})
}

func wantsTOON(r *http.Request, mode string) bool {
	if mode != "keyword" {
		return false
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	if strings.Contains(accept, strings.ToLower(api.ContentTypeTOON)) {
		return true
	}
	return isTOONContentType(r.Header.Get("Content-Type"))
}

func requestMode(r *http.Request) string {
	if strings.Contains(r.URL.Path, "/semantic") {
		return "semantic"
	}
	if strings.Contains(r.URL.Path, "/read") {
		return "read"
	}
	return "keyword"
}

func isTOONContentType(v string) bool {
	if strings.TrimSpace(v) == "" {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(v)
	if err != nil {
		return strings.EqualFold(strings.TrimSpace(v), api.ContentTypeTOON)
	}
	return strings.EqualFold(mediaType, api.ContentTypeTOON)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeTOON(w http.ResponseWriter, status int, v any) {
	b, err := toon.Marshal(v)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, api.ErrorResponse{Error: "failed to encode TOON response"})
		return
	}
	w.Header().Set("Content-Type", api.ContentTypeTOON+"; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(b)
	if len(b) == 0 || b[len(b)-1] != '\n' {
		_, _ = w.Write([]byte("\n"))
	}
}

func writeText(w http.ResponseWriter, status int, b []byte) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(b)
	if len(b) == 0 || b[len(b)-1] != '\n' {
		_, _ = w.Write([]byte("\n"))
	}
}
