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
	if len(c.Keyword.Providers) != 2 {
		t.Fatalf("expected 2 keyword providers, got %d", len(c.Keyword.Providers))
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
