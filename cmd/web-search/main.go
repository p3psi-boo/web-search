package main

import (
	"bytes"
	"encoding/json"
	"flag"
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
	mode, args := parseMode(os.Args[1:])

	fs := flag.NewFlagSet("web-search", flag.ExitOnError)
	fs.SetOutput(os.Stderr)

	var (
		queryFlag    string
		platformFlag string
		modelFlag    string
	)
	fs.StringVar(&queryFlag, "query", "", "search query")
	fs.StringVar(&platformFlag, "platform", "", "optional platform hint for semantic search")
	fs.StringVar(&modelFlag, "model", "", "optional model override for semantic search")
	fs.Usage = func() {
		printUsage(os.Stderr)
	}
	if err := fs.Parse(args); err != nil {
		fatalf("parse flags: %v", err)
	}

	query := strings.TrimSpace(queryFlag)
	if query == "" {
		query = strings.TrimSpace(strings.Join(fs.Args(), " "))
	}
	if query == "" {
		printUsage(os.Stderr)
		os.Exit(1)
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
	endpoint := base.ResolveReference(&url.URL{Path: "/search/" + mode})

	body, err := json.Marshal(api.SearchRequest{
		Query:    query,
		Platform: strings.TrimSpace(platformFlag),
		Model:    strings.TrimSpace(modelFlag),
	})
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
		if strings.TrimSpace(r.URL) != "" {
			fmt.Printf("   %s\n", r.URL)
		}
		if strings.TrimSpace(r.Snippet) != "" {
			fmt.Printf("   %s\n", strings.TrimSpace(r.Snippet))
		}
		if strings.TrimSpace(r.Source) != "" {
			fmt.Printf("   source: %s\n", strings.TrimSpace(r.Source))
		}
		fmt.Println()
	}
}

func parseMode(args []string) (string, []string) {
	if len(args) == 0 {
		return "keyword", args
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "keyword", "semantic":
		return strings.ToLower(strings.TrimSpace(args[0])), args[1:]
	default:
		return "keyword", args
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  web-search keyword [--query QUERY] [query]")
	fmt.Fprintln(w, "  web-search semantic [--query QUERY] [--platform PLATFORM] [--model MODEL] [query]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "notes:")
	fmt.Fprintln(w, "  - bare 'web-search QUERY' defaults to keyword search")
	fmt.Fprintln(w, "  - semantic search currently uses grok")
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
