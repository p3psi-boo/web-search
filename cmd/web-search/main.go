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
		queryFlag         string
		platformFlag      string
		modelFlag         string
		depthFlag         string
		maxResultsFlag    int
		topicFlag         string
		timeRangeFlag     string
		includeAnswerFlag bool
		includeRawFlag    bool
		fastFlag          bool
		fullFlag          bool
	)
	fs.StringVar(&queryFlag, "query", "", "search query")
	fs.StringVar(&platformFlag, "platform", "", "optional platform hint for semantic search")
	fs.StringVar(&modelFlag, "model", "", "optional model override for semantic search")
	fs.StringVar(&depthFlag, "depth", "", "keyword search depth, used by providers like tavily")
	fs.IntVar(&maxResultsFlag, "max-results", 0, "keyword search max results, used by providers like tavily and ollama")
	fs.StringVar(&topicFlag, "topic", "", "keyword search topic, used by providers like tavily")
	fs.StringVar(&timeRangeFlag, "time-range", "", "keyword search time range, used by providers like tavily")
	fs.BoolVar(&includeAnswerFlag, "include-answer", false, "keyword search: include provider answer when supported")
	fs.BoolVar(&includeRawFlag, "include-raw", false, "keyword search: include raw content when supported")
	fs.BoolVar(&fastFlag, "fast", false, "return as soon as the first engine succeeds")
	fs.BoolVar(&fullFlag, "full", false, "wait for all engines and merge their results")
	fs.Usage = func() {
		printUsage(os.Stderr)
	}
	if err := fs.Parse(args); err != nil {
		fatalf("parse flags: %v", err)
	}
	if fastFlag && fullFlag {
		fatalf("--fast and --full are mutually exclusive")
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
		Query:         query,
		Mode:          resolveMode(fastFlag, fullFlag),
		Platform:      strings.TrimSpace(platformFlag),
		Model:         strings.TrimSpace(modelFlag),
		Depth:         strings.TrimSpace(depthFlag),
		MaxResults:    maxResultsFlag,
		Topic:         strings.TrimSpace(topicFlag),
		TimeRange:     strings.TrimSpace(timeRangeFlag),
		IncludeAnswer: includeAnswerFlag,
		IncludeRaw:    includeRawFlag,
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
	fmt.Fprintln(w, "  web-search keyword [--fast|--full] [--query QUERY] [--depth basic|advanced] [--max-results N] [--topic general|news|finance] [--time-range day|week|month|year] [--include-answer] [--include-raw] [query]")
	fmt.Fprintln(w, "  web-search semantic [--fast|--full] [--query QUERY] [--platform PLATFORM] [--model MODEL] [query]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "notes:")
	fmt.Fprintln(w, "  - bare 'web-search QUERY' defaults to keyword search")
	fmt.Fprintln(w, "  - search mode defaults to full; use --fast to return on first successful engine")
	fmt.Fprintln(w, "  - semantic search currently uses grok")
	fmt.Fprintln(w, "  - keyword search supports provider-specific options such as tavily depth/topic filters and ollama max-results")
}

func resolveMode(fast, full bool) string {
	if fast {
		return "fast"
	}
	if full {
		return "full"
	}
	return ""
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
