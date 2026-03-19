package reader

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
)

func TestDefaultBaseURLs(t *testing.T) {
	c := New()
	if !reflect.DeepEqual(c.baseURLs, []string{
		"https://r.jina.ai/",
		"https://markdown.new/",
		"https://defuddle.md/",
	}) {
		t.Fatalf("unexpected default base urls: %#v", c.baseURLs)
	}
}

func TestNormalizeTargetURL(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "https", input: "https://example.com/post", want: "https://example.com/post"},
		{name: "http", input: "http://example.com/post", want: "http://example.com/post"},
		{name: "bare host", input: "example.com/post", want: "https://example.com/post"},
		{name: "empty", input: "   ", wantErr: true},
		{name: "unsupported scheme", input: "ftp://example.com/post", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeTargetURL(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("normalizeTargetURL: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestReadChoosesRandomPrimary(t *testing.T) {
	var mu sync.Mutex
	requests := make([]string, 0, 2)

	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, "first")
		mu.Unlock()
		fmt.Fprint(w, "first")
	}))
	defer first.Close()

	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, "second")
		mu.Unlock()
		fmt.Fprint(w, "second")
	}))
	defer second.Close()

	c := New(
		WithBaseURLs(first.URL, second.URL),
		WithChooser(func(n int) int { return 1 }),
	)

	body, err := c.Read(context.Background(), "https://example.com/article")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if string(body) != "second" {
		t.Fatalf("unexpected body: %q", string(body))
	}

	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(requests, []string{"second"}) {
		t.Fatalf("unexpected request order: %#v", requests)
	}
}

func TestReadFallsBackToNextProvider(t *testing.T) {
	var mu sync.Mutex
	requests := make([]string, 0, 2)

	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, "first")
		mu.Unlock()
		fmt.Fprint(w, "first")
	}))
	defer first.Close()

	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, "second")
		mu.Unlock()
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer second.Close()

	c := New(
		WithBaseURLs(first.URL, second.URL),
		WithChooser(func(n int) int { return 1 }),
	)

	body, err := c.Read(context.Background(), "example.com/article")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if string(body) != "first" {
		t.Fatalf("unexpected body: %q", string(body))
	}

	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(requests, []string{"second", "first"}) {
		t.Fatalf("unexpected request order: %#v", requests)
	}
}
