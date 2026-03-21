package main

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toon-format/toon-go"

	"web-search/internal/api"
)

func TestParseCommand(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantCmd string
		wantLen int
	}{
		{name: "default keyword", args: []string{"golang"}, wantCmd: "keyword", wantLen: 1},
		{name: "keyword", args: []string{"keyword", "golang"}, wantCmd: "keyword", wantLen: 1},
		{name: "semantic", args: []string{"semantic", "golang"}, wantCmd: "semantic", wantLen: 1},
		{name: "read", args: []string{"read", "https://example.com"}, wantCmd: "read", wantLen: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotCmd, gotArgs := parseCommand(tt.args)
			if gotCmd != tt.wantCmd {
				t.Fatalf("got command %q want %q", gotCmd, tt.wantCmd)
			}
			if len(gotArgs) != tt.wantLen {
				t.Fatalf("got %d args want %d", len(gotArgs), tt.wantLen)
			}
		})
	}
}

func TestShouldUseTOON(t *testing.T) {
	if !shouldUseTOON("keyword", false, "http://127.0.0.1:8080") {
		t.Fatalf("expected loopback keyword search to use TOON by default")
	}
	if !shouldUseTOON("keyword", false, "http://localhost:8080") {
		t.Fatalf("expected localhost keyword search to use TOON")
	}
	if shouldUseTOON("keyword", false, "https://search.bubu.flandre.net") {
		t.Fatalf("expected remote keyword search to default to JSON")
	}
	if shouldUseTOON("keyword", true, "http://127.0.0.1:8080") {
		t.Fatalf("expected --json to disable TOON for keyword search")
	}
	if shouldUseTOON("semantic", false, "http://127.0.0.1:8080") {
		t.Fatalf("expected semantic search to keep using JSON")
	}
	if shouldUseTOON("read", false, "http://127.0.0.1:8080") {
		t.Fatalf("expected read to avoid TOON request encoding")
	}
}

func TestParseCurlOutput(t *testing.T) {
	body, status, err := parseCurlOutput([]byte("{\"results\":[]}\n__WEB_SEARCH_STATUS__:200"))
	if err != nil {
		t.Fatalf("parseCurlOutput: %v", err)
	}
	if status != 200 {
		t.Fatalf("status mismatch: got %d", status)
	}
	if !bytes.Equal(body, []byte("{\"results\":[]}")) {
		t.Fatalf("body mismatch: %q", string(body))
	}
}

func TestShouldTryCurlFallback(t *testing.T) {
	loopbackURL := mustParseURLForTest(t, "http://127.0.0.1:8080/search/keyword")
	if shouldTryCurlFallback(loopbackURL) {
		t.Fatalf("expected loopback server to avoid curl fallback")
	}

	remoteURL := mustParseURLForTest(t, "https://search.bubu.flandre.net/search/keyword")
	if !shouldTryCurlFallback(remoteURL) {
		t.Fatalf("expected remote server to allow curl fallback")
	}
}

func TestEncodeRequestJSON(t *testing.T) {
	b, contentType, err := encodeRequest(api.SearchRequest{Query: "golang"}, false)
	if err != nil {
		t.Fatalf("encodeRequest: %v", err)
	}
	if contentType != "application/json" {
		t.Fatalf("unexpected content type: %q", contentType)
	}
	if len(b) == 0 || b[0] != '{' {
		t.Fatalf("expected JSON payload, got %q", string(b))
	}
}

func TestEncodeRequestTOON(t *testing.T) {
	req := api.SearchRequest{
		Query:         "golang",
		Mode:          "fast",
		Depth:         "advanced",
		MaxResults:    5,
		Topic:         "news",
		TimeRange:     "week",
		IncludeAnswer: true,
		IncludeRaw:    true,
	}

	b, contentType, err := encodeRequest(req, true)
	if err != nil {
		t.Fatalf("encodeRequest: %v", err)
	}
	if contentType != api.ContentTypeTOON {
		t.Fatalf("unexpected content type: %q", contentType)
	}

	var decoded api.SearchRequest
	if err := toon.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("decode TOON payload: %v", err)
	}
	if decoded != req {
		t.Fatalf("decoded request mismatch: got %#v want %#v", decoded, req)
	}
}

func TestDefaultClientConfigPathUsesXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/ws-xdg")

	got, err := defaultClientConfigPath()
	if err != nil {
		t.Fatalf("defaultClientConfigPath: %v", err)
	}

	want := filepath.Join("/tmp/ws-xdg", "web-search", "client.toml")
	if got != want {
		t.Fatalf("defaultClientConfigPath mismatch: got %q want %q", got, want)
	}
}

func TestLoadClientRuntimeConfigFromClientSection(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "client.toml")
	err := os.WriteFile(configPath, []byte(strings.TrimSpace(`
		user_token = "root-token"
		server_url = "http://root:8080"

		[client]
		user_token = "client-token"
		server_url = "http://client:8080"
	`)), 0o644)
	if err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("USER_TOKEN", "")
	t.Setenv("WEB_SEARCH_SERVER_URL", "")
	t.Setenv("WEB_SEARCH_CLIENT_CONFIG", "")

	cfg, err := loadClientRuntimeConfig(configPath)
	if err != nil {
		t.Fatalf("loadClientRuntimeConfig: %v", err)
	}
	if cfg.UserToken != "client-token" {
		t.Fatalf("token mismatch: got %q", cfg.UserToken)
	}
	if cfg.ServerURL != "http://client:8080" {
		t.Fatalf("server URL mismatch: got %q", cfg.ServerURL)
	}
}

func TestLoadClientRuntimeConfigEnvOverridesFile(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "client.toml")
	err := os.WriteFile(configPath, []byte("user_token = \"from-file\"\nserver_url = \"http://from-file:8080\"\n"), 0o644)
	if err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("USER_TOKEN", "from-env")
	t.Setenv("WEB_SEARCH_SERVER_URL", "http://from-env:8080")
	t.Setenv("WEB_SEARCH_CLIENT_CONFIG", "")

	cfg, err := loadClientRuntimeConfig(configPath)
	if err != nil {
		t.Fatalf("loadClientRuntimeConfig: %v", err)
	}
	if cfg.UserToken != "from-env" {
		t.Fatalf("token mismatch: got %q", cfg.UserToken)
	}
	if cfg.ServerURL != "http://from-env:8080" {
		t.Fatalf("server URL mismatch: got %q", cfg.ServerURL)
	}
}

func TestLoadClientConfigFileMissingDefaultIsAllowed(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("WEB_SEARCH_CLIENT_CONFIG", "")

	cfg, err := loadClientConfigFile("")
	if err != nil {
		t.Fatalf("loadClientConfigFile: %v", err)
	}
	if cfg != (clientConfigSection{}) {
		t.Fatalf("expected empty config, got %#v", cfg)
	}
}

func mustParseURLForTest(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse URL %q: %v", raw, err)
	}
	return u
}
