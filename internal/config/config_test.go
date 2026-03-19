package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_MinimalKeywordProviders(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(`
[server]
addr = "127.0.0.1:9999"

[keyword]
providers = ["metaso"]

[metaso]
keys = ["k1", "k2"]
`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Server.Addr != "127.0.0.1:9999" {
		t.Fatalf("unexpected addr: %q", c.Server.Addr)
	}
	if c.Metaso.BaseURL == "" {
		t.Fatalf("expected metaso base url default")
	}
	if c.Metaso.Params.Size != 10 {
		t.Fatalf("expected default size 10")
	}
	if len(c.Semantic.Providers) != 0 {
		t.Fatalf("expected semantic providers to stay empty")
	}
}

func TestLoad_TrimsAndDeduplicatesAuthTokens(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(`
[keyword]
providers = ["metaso"]

[server]
auth_tokens = [" token-1 ", "token-2", "token-1", ""]

[metaso]
keys = ["k1"]
`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.Server.AuthTokens) != 2 || c.Server.AuthTokens[0] != "token-1" || c.Server.AuthTokens[1] != "token-2" {
		t.Fatalf("unexpected auth tokens: %#v", c.Server.AuthTokens)
	}
}

func TestLoad_TavilyEnvFallbackForKeyword(t *testing.T) {
	t.Setenv("TAVILY_MASTER_KEY", "tvly-test")
	t.Setenv("TAVILY_API_URL", "https://tavily.example")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(`
[keyword]
providers = ["tavily"]
`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Tavily.MasterKey != "tvly-test" {
		t.Fatalf("unexpected tavily master key: %q", c.Tavily.MasterKey)
	}
	if c.Tavily.BaseURL != "https://tavily.example" {
		t.Fatalf("unexpected tavily base url: %q", c.Tavily.BaseURL)
	}
	if c.Tavily.Params.SearchDepth != "basic" || c.Tavily.Params.MaxResults != 5 || c.Tavily.Params.Topic != "general" {
		t.Fatalf("expected tavily defaults to be applied")
	}
}

func TestLoad_OllamaEnvFallbackForKeyword(t *testing.T) {
	t.Setenv("OLLAMA_API_KEY", "ollama-test")
	t.Setenv("OLLAMA_API_URL", "https://ollama.example")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(`
[keyword]
providers = ["ollama"]
`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Ollama.APIKey != "ollama-test" {
		t.Fatalf("unexpected ollama api key: %q", c.Ollama.APIKey)
	}
	if len(c.Ollama.Keys) != 1 || c.Ollama.Keys[0] != "ollama-test" {
		t.Fatalf("unexpected ollama keys: %#v", c.Ollama.Keys)
	}
	if c.Ollama.BaseURL != "https://ollama.example" {
		t.Fatalf("unexpected ollama base url: %q", c.Ollama.BaseURL)
	}
	if c.Ollama.Params.MaxResults != 5 {
		t.Fatalf("expected ollama default max_results=5, got %d", c.Ollama.Params.MaxResults)
	}
}

func TestLoad_OllamaEnvFallbackForMultipleKeys(t *testing.T) {
	t.Setenv("OLLAMA_API_KEYS", "k1, k2\nk1")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(`
[keyword]
providers = ["ollama"]
`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.Ollama.Keys) != 2 || c.Ollama.Keys[0] != "k1" || c.Ollama.Keys[1] != "k2" {
		t.Fatalf("unexpected ollama keys: %#v", c.Ollama.Keys)
	}
	if c.Ollama.APIKey != "k1" {
		t.Fatalf("unexpected canonical ollama api key: %q", c.Ollama.APIKey)
	}
}

func TestLoad_GrokEnvFallbackForSemantic(t *testing.T) {
	t.Setenv("GROK_API_KEY", "xai-test")
	t.Setenv("GROK_API_URL", "https://grok.example")
	t.Setenv("GROK_MODEL", "grok-test")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(`
[semantic]
providers = ["grok"]
`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Grok.APIKey != "xai-test" {
		t.Fatalf("unexpected grok api key: %q", c.Grok.APIKey)
	}
	if c.Grok.BaseURL != "https://grok.example" {
		t.Fatalf("unexpected grok base url: %q", c.Grok.BaseURL)
	}
	if c.Grok.Model != "grok-test" {
		t.Fatalf("unexpected grok model: %q", c.Grok.Model)
	}
}

func TestLoad_InfersKeywordAndSemanticProviders(t *testing.T) {
	t.Setenv("GROK_API_KEY", "xai-test")
	t.Setenv("TAVILY_MASTER_KEY", "tvly-test")
	t.Setenv("OLLAMA_API_KEY", "ollama-test")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(`
[metaso]
keys = ["k1"]

[searxng]
base_url = "http://127.0.0.1:8888"
`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.Keyword.Providers) != 4 {
		t.Fatalf("expected 4 keyword providers, got %d", len(c.Keyword.Providers))
	}
	if len(c.Semantic.Providers) != 1 || c.Semantic.Providers[0] != "grok" {
		t.Fatalf("expected semantic provider grok, got %#v", c.Semantic.Providers)
	}
}

func TestLoad_RequiresAtLeastOneSearchMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(`
[server]
addr = "127.0.0.1:9999"
`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	_, err := Load(path)
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestLoad_RejectsWrongProviderCategory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(`
[keyword]
providers = ["grok"]

[grok]
api_key = "xai-test"
`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	_, err := Load(path)
	if err == nil {
		t.Fatalf("expected error")
	}
}
