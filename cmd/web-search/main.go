package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
	"github.com/toon-format/toon-go"

	"web-search/internal/api"
)

func main() {
	command, args := parseCommand(os.Args[1:])

	switch command {
	case "read":
		runRead(args)
	default:
		runSearch(command, args)
	}
}

func runSearch(mode string, args []string) {
	fs := flag.NewFlagSet("web-search", flag.ExitOnError)
	fs.SetOutput(os.Stderr)

	var (
		configFlag        string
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
		jsonFlag          bool
	)
	fs.StringVar(&configFlag, "config", "", "path to client config file (default: $WEB_SEARCH_CLIENT_CONFIG or XDG config path)")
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
	fs.BoolVar(&jsonFlag, "json", false, "keyword search: force JSON instead of automatic TOON/JSON selection")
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

	clientCfg := mustClientRuntimeConfig(configFlag)
	base := mustParseServerBaseURL(clientCfg.ServerURL)
	endpoint := base.ResolveReference(&url.URL{Path: "/search/" + mode})
	useTOON := shouldUseTOON(mode, jsonFlag, clientCfg.ServerURL)

	searchReq := api.SearchRequest{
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
	}

	body, contentType, err := encodeRequest(searchReq, useTOON)
	if err != nil {
		fatalf("encode request: %v", err)
	}

	req, err := http.NewRequest(http.MethodPost, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		fatalf("create request: %v", err)
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+clientCfg.UserToken)
	if useTOON {
		req.Header.Set("Accept", api.ContentTypeTOON)
	}

	resp, err := doRequest(req, 20*time.Second)
	if err != nil {
		fatalf("request failed: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		b := truncateBytes(resp.Body, 4096)
		fatalf("server returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	if useTOON {
		printRawResponse(bytes.NewReader(resp.Body))
		return
	}

	var sr api.SearchResponse
	if err := json.NewDecoder(bytes.NewReader(resp.Body)).Decode(&sr); err != nil {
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

func runRead(args []string) {
	fs := flag.NewFlagSet("web-search read", flag.ExitOnError)
	fs.SetOutput(os.Stderr)

	var (
		configFlag    string
		targetURLFlag string
	)
	fs.StringVar(&targetURLFlag, "url", "", "URL to fetch as markdown/plain text")
	fs.StringVar(&configFlag, "config", "", "path to client config file (default: $WEB_SEARCH_CLIENT_CONFIG or XDG config path)")
	fs.Usage = func() {
		printUsage(os.Stderr)
	}
	if err := fs.Parse(args); err != nil {
		fatalf("parse flags: %v", err)
	}

	targetURL := strings.TrimSpace(targetURLFlag)
	if targetURL == "" {
		targetURL = strings.TrimSpace(strings.Join(fs.Args(), " "))
	}
	if targetURL == "" {
		printUsage(os.Stderr)
		os.Exit(1)
	}

	clientCfg := mustClientRuntimeConfig(configFlag)
	base := mustParseServerBaseURL(clientCfg.ServerURL)
	endpoint := base.ResolveReference(&url.URL{Path: "/read"})
	q := endpoint.Query()
	q.Set("url", targetURL)
	endpoint.RawQuery = q.Encode()

	req, err := http.NewRequest(http.MethodGet, endpoint.String(), nil)
	if err != nil {
		fatalf("create request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+clientCfg.UserToken)
	req.Header.Set("Accept", "text/plain, text/markdown; q=0.9, */*; q=0.1")

	resp, err := doRequest(req, 60*time.Second)
	if err != nil {
		fatalf("request failed: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		b := truncateBytes(resp.Body, 4096)
		fatalf("server returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	printRawResponse(bytes.NewReader(resp.Body))
}

func parseCommand(args []string) (string, []string) {
	if len(args) == 0 {
		return "keyword", args
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "keyword", "semantic", "read":
		return strings.ToLower(strings.TrimSpace(args[0])), args[1:]
	default:
		return "keyword", args
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  web-search keyword [--config PATH] [--fast|--full] [--json] [--query QUERY] [--depth basic|advanced] [--max-results N] [--topic general|news|finance] [--time-range day|week|month|year] [--include-answer] [--include-raw] [query]")
	fmt.Fprintln(w, "  web-search semantic [--config PATH] [--fast|--full] [--query QUERY] [--platform PLATFORM] [--model MODEL] [query]")
	fmt.Fprintln(w, "  web-search read [--config PATH] <url>")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "notes:")
	fmt.Fprintln(w, "  - bare 'web-search QUERY' defaults to keyword search")
	fmt.Fprintln(w, "  - search mode defaults to full; use --fast to return on first successful engine")
	fmt.Fprintln(w, "  - semantic search currently uses grok")
	fmt.Fprintln(w, "  - keyword search uses TOON only for loopback servers (127.0.0.1/localhost); remote servers default to JSON")
	fmt.Fprintln(w, "  - read fetches markdown/plain text for a URL via the server")
	fmt.Fprintln(w, "  - keyword search supports provider-specific options such as tavily depth/topic filters and ollama max-results")
	fmt.Fprintln(w, "  - client config lookup order: --config, WEB_SEARCH_CLIENT_CONFIG, XDG path (~/.config/web-search/client.toml)")
	fmt.Fprintln(w, "  - runtime values prefer env vars: USER_TOKEN/WEB_SEARCH_SERVER_URL override config file")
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

func shouldUseTOON(mode string, jsonFlag bool, serverURL string) bool {
	if mode != "keyword" || jsonFlag {
		return false
	}
	return isLoopbackServerURL(serverURL)
}

func isLoopbackServerURL(serverURL string) bool {
	if strings.TrimSpace(serverURL) == "" {
		return true
	}

	parsed, err := url.Parse(serverURL)
	if err != nil {
		return false
	}

	host := strings.TrimSpace(parsed.Hostname())
	if host == "" {
		return true
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}

	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func encodeRequest(req api.SearchRequest, useTOON bool) ([]byte, string, error) {
	if useTOON {
		b, err := toon.Marshal(req)
		return b, api.ContentTypeTOON, err
	}
	b, err := json.Marshal(req)
	return b, "application/json", err
}

type bufferedResponse struct {
	StatusCode int
	Body       []byte
}

func doRequest(req *http.Request, timeout time.Duration) (bufferedResponse, error) {
	hc := &http.Client{Timeout: timeout}
	resp, err := hc.Do(req)
	if err != nil {
		if shouldTryCurlFallback(req.URL) {
			return doCurlRequest(req, timeout)
		}
		return bufferedResponse{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return bufferedResponse{}, fmt.Errorf("read response: %w", err)
	}

	return bufferedResponse{StatusCode: resp.StatusCode, Body: body}, nil
}

func shouldTryCurlFallback(u *url.URL) bool {
	return u != nil && !isLoopbackServerURL(u.String())
}

func doCurlRequest(req *http.Request, timeout time.Duration) (bufferedResponse, error) {
	if req.URL == nil {
		return bufferedResponse{}, fmt.Errorf("request URL is required")
	}

	if _, err := exec.LookPath("curl"); err != nil {
		return bufferedResponse{}, err
	}

	args := []string{
		"-sS",
		"--http1.1",
		"-X", req.Method,
		"--max-time", strconv.FormatInt(int64(timeout/time.Second), 10),
		"-w", "\n__WEB_SEARCH_STATUS__:%{http_code}",
	}
	for name, values := range req.Header {
		for _, value := range values {
			args = append(args, "-H", name+": "+value)
		}
	}

	stdin, err := requestBodyBytes(req)
	if err != nil {
		return bufferedResponse{}, err
	}
	if len(stdin) > 0 {
		args = append(args, "--data-binary", "@-")
	}
	args = append(args, req.URL.String())

	cmd := exec.Command("curl", args...)
	cmd.Stdin = bytes.NewReader(stdin)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return bufferedResponse{}, fmt.Errorf("curl fallback failed: %w: %s", err, strings.TrimSpace(string(output)))
	}

	body, statusCode, err := parseCurlOutput(output)
	if err != nil {
		return bufferedResponse{}, err
	}
	return bufferedResponse{StatusCode: statusCode, Body: body}, nil
}

func requestBodyBytes(req *http.Request) ([]byte, error) {
	if req.Body == nil {
		return nil, nil
	}
	if req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			return nil, fmt.Errorf("clone request body: %w", err)
		}
		defer body.Close()
		b, err := io.ReadAll(body)
		if err != nil {
			return nil, fmt.Errorf("read request body: %w", err)
		}
		return b, nil
	}
	b, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, fmt.Errorf("read request body: %w", err)
	}
	req.Body = io.NopCloser(bytes.NewReader(b))
	return b, nil
}

func parseCurlOutput(output []byte) ([]byte, int, error) {
	marker := []byte("\n__WEB_SEARCH_STATUS__:")
	idx := bytes.LastIndex(output, marker)
	if idx < 0 {
		return nil, 0, fmt.Errorf("curl fallback: missing status marker")
	}
	statusText := strings.TrimSpace(string(output[idx+len(marker):]))
	statusCode, err := strconv.Atoi(statusText)
	if err != nil {
		return nil, 0, fmt.Errorf("curl fallback: parse status %q: %w", statusText, err)
	}
	return bytes.TrimSuffix(output[:idx], []byte("\n")), statusCode, nil
}

func truncateBytes(b []byte, limit int) []byte {
	if len(b) <= limit {
		return b
	}
	return b[:limit]
}

func printRawResponse(r io.Reader) {
	b, err := io.ReadAll(r)
	if err != nil {
		fatalf("read response: %v", err)
	}
	if len(b) == 0 {
		return
	}
	_, _ = os.Stdout.Write(b)
	if b[len(b)-1] != '\n' {
		fmt.Println()
	}
}

const defaultServerURL = "http://127.0.0.1:8080"

type clientRuntimeConfig struct {
	UserToken string
	ServerURL string
}

type clientConfigFile struct {
	UserToken string              `toml:"user_token"`
	ServerURL string              `toml:"server_url"`
	Client    clientConfigSection `toml:"client"`
}

type clientConfigSection struct {
	UserToken string `toml:"user_token"`
	ServerURL string `toml:"server_url"`
}

func mustClientRuntimeConfig(configPathFlag string) clientRuntimeConfig {
	cfg, err := loadClientRuntimeConfig(configPathFlag)
	if err != nil {
		fatalf("%v", err)
	}
	return cfg
}

func loadClientRuntimeConfig(configPathFlag string) (clientRuntimeConfig, error) {
	fileCfg, err := loadClientConfigFile(configPathFlag)
	if err != nil {
		return clientRuntimeConfig{}, err
	}

	token := strings.TrimSpace(os.Getenv("USER_TOKEN"))
	if token == "" {
		token = fileCfg.UserToken
	}
	if token == "" {
		return clientRuntimeConfig{}, fmt.Errorf("USER_TOKEN is required (env USER_TOKEN, config user_token, or [client].user_token)")
	}

	serverURL := strings.TrimSpace(os.Getenv("WEB_SEARCH_SERVER_URL"))
	if serverURL == "" {
		serverURL = fileCfg.ServerURL
	}
	if serverURL == "" {
		serverURL = defaultServerURL
	}

	return clientRuntimeConfig{
		UserToken: token,
		ServerURL: serverURL,
	}, nil
}

func loadClientConfigFile(configPathFlag string) (clientConfigSection, error) {
	configPath, requireFile, err := resolveClientConfigPath(configPathFlag)
	if err != nil {
		return clientConfigSection{}, err
	}
	if strings.TrimSpace(configPath) == "" {
		return clientConfigSection{}, nil
	}

	b, err := os.ReadFile(configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && !requireFile {
			return clientConfigSection{}, nil
		}
		return clientConfigSection{}, fmt.Errorf("read client config %q: %w", configPath, err)
	}

	var parsed clientConfigFile
	if err := toml.Unmarshal(b, &parsed); err != nil {
		return clientConfigSection{}, fmt.Errorf("parse client config %q: %w", configPath, err)
	}

	cfg := clientConfigSection{
		UserToken: strings.TrimSpace(parsed.UserToken),
		ServerURL: strings.TrimSpace(parsed.ServerURL),
	}
	if v := strings.TrimSpace(parsed.Client.UserToken); v != "" {
		cfg.UserToken = v
	}
	if v := strings.TrimSpace(parsed.Client.ServerURL); v != "" {
		cfg.ServerURL = v
	}

	return cfg, nil
}

func resolveClientConfigPath(configPathFlag string) (string, bool, error) {
	if v := strings.TrimSpace(configPathFlag); v != "" {
		return v, true, nil
	}
	if v := strings.TrimSpace(os.Getenv("WEB_SEARCH_CLIENT_CONFIG")); v != "" {
		return v, true, nil
	}
	v, err := defaultClientConfigPath()
	return v, false, err
}

func defaultClientConfigPath() (string, error) {
	if v := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); v != "" {
		return filepath.Join(v, "web-search", "client.toml"), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil
	}
	home = strings.TrimSpace(home)
	if home == "" {
		return "", nil
	}

	return filepath.Join(home, ".config", "web-search", "client.toml"), nil
}

func mustParseServerBaseURL(serverURL string) *url.URL {
	base, err := url.Parse(serverURL)
	if err != nil {
		fatalf("invalid WEB_SEARCH_SERVER_URL: %v", err)
	}
	return base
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
