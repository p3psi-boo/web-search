package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"web-search/internal/api"
)

func main() {
	query := strings.TrimSpace(strings.Join(os.Args[1:], " "))
	if query == "" {
		fatalf("usage: web-search <query>")
	}

	token := strings.TrimSpace(os.Getenv("USER_TOKEN"))
	if token == "" {
		fatalf("USER_TOKEN is required")
	}

	serverURL := strings.TrimSpace(os.Getenv("WEB_SEARCH_SERVER_URL"))
	if serverURL == "" {
		serverURL = "http://127.0.0.1:8080"
	}

	base, err := url.Parse(serverURL)
	if err != nil {
		fatalf("invalid WEB_SEARCH_SERVER_URL: %v", err)
	}
	endpoint := base.ResolveReference(&url.URL{Path: "/search"})

	body, err := json.Marshal(api.SearchRequest{Query: query})
	if err != nil {
		fatalf("encode request: %v", err)
	}

	hc := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest(http.MethodPost, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		fatalf("create request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := hc.Do(req)
	if err != nil {
		fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		fatalf("server returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	var sr api.SearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		fatalf("decode response: %v", err)
	}

	if len(sr.Results) == 0 {
		fmt.Println("No results")
		return
	}

	for i, r := range sr.Results {
		fmt.Printf("%d. %s\n", i+1, emptyIf(r.Title, r.URL))
		fmt.Printf("   %s\n", r.URL)
		if strings.TrimSpace(r.Snippet) != "" {
			fmt.Printf("   %s\n", strings.TrimSpace(r.Snippet))
		}
		if strings.TrimSpace(r.Source) != "" {
			fmt.Printf("   source: %s\n", strings.TrimSpace(r.Source))
		}
		fmt.Println()
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

func emptyIf(a, fallback string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return fallback
}
