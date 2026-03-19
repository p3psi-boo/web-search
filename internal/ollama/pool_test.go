package ollama

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"web-search/internal/api"
)

func TestPool_RoundRobin(t *testing.T) {
	var calls1, calls2 int32

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer k1":
			atomic.AddInt32(&calls1, 1)
		case "Bearer k2":
			atomic.AddInt32(&calls2, 1)
		default:
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"results":[{"title":"t","url":"https://example.com","content":"s"}]}`))
	}))
	defer ts.Close()

	p, err := NewPool([]string{"k1", "k2"}, ts.URL)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}

	for i := 0; i < 10; i++ {
		_, err := p.Search(context.Background(), api.SearchRequest{Query: "q"})
		if err != nil {
			t.Fatalf("Search: %v", err)
		}
	}

	if calls1 == 0 || calls2 == 0 {
		t.Fatalf("expected both keys to be used, calls1=%d calls2=%d", calls1, calls2)
	}
}

func TestPool_ReadFailover(t *testing.T) {
	var calls1, calls2 int32

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer bad":
			atomic.AddInt32(&calls1, 1)
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		case "Bearer good":
			atomic.AddInt32(&calls2, 1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"title":"Example","content":"body","links":["https://example.com"]}`))
			return
		default:
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
	}))
	defer ts.Close()

	p, err := NewPool([]string{"bad", "good"}, ts.URL)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}

	body, err := p.Read(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(body) == 0 {
		t.Fatalf("expected body")
	}
	if calls1 == 0 || calls2 == 0 {
		t.Fatalf("expected failover to second key, calls1=%d calls2=%d", calls1, calls2)
	}
}
