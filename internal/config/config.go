package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Config is the root config for web-search-server.
//
// TOML layout example:
//
//	[server]
//	addr = "0.0.0.0:8080"
//	require_auth_header = true
//	auth_tokens = ["change-me"]
//
//	[keyword]
//	providers = ["metaso", "searxng", "tavily", "ollama"]
//	max_results = 0
//
//	[semantic]
//	providers = ["grok"]
//	max_results = 0
//
//	[metaso]
//	base_url = "https://metaso.cn"
//	keys = ["mk-...", "mk-..."]
//	timeout_seconds = 20
//
//	[metaso.params]
//	scope = "webpage"
//	size = 10
//	include_summary = false
//	include_raw_content = false
//	concise_snippet = false
//
//	[searxng]
//	base_url = "http://127.0.0.1:8888"
//	timeout_seconds = 15
//
//	[tavily]
//	base_url = "https://api.tavily.com"
//	master_key = "tvly-..."
//	timeout_seconds = 20
//
//	[tavily.params]
//	search_depth = "basic"
//	max_results = 5
//	topic = "general"
//	time_range = ""
//	include_answer = false
//	include_raw_content = false
//
//	[ollama]
//	base_url = "https://ollama.com"
//	# Either api_key or keys may be used. keys enables round-robin + failover.
//	api_key = "ollama_..."
//	keys = ["ollama_...", "ollama_..."]
//	timeout_seconds = 20
//
//	[ollama.params]
//	max_results = 5
//
//	[grok]
//	base_url = "https://api.x.ai"
//	api_key = "xai-..."
//	model = "grok-4.1-fast"
//	timeout_seconds = 30
type Config struct {
	Server   ServerConfig     `toml:"server"`
	Keyword  SearchModeConfig `toml:"keyword"`
	Semantic SearchModeConfig `toml:"semantic"`
	Metaso   MetasoConfig     `toml:"metaso"`
	Searx    SearxngConfig    `toml:"searxng"`
	Tavily   TavilyConfig     `toml:"tavily"`
	Ollama   OllamaConfig     `toml:"ollama"`
	Grok     GrokConfig       `toml:"grok"`
}

type ServerConfig struct {
	Addr              string   `toml:"addr"`
	RequireAuthHeader *bool    `toml:"require_auth_header"`
	AuthTokens        []string `toml:"auth_tokens"`
}

type SearchModeConfig struct {
	Providers  []string `toml:"providers"`
	MaxResults int      `toml:"max_results"`
}

type MetasoConfig struct {
	BaseURL        string       `toml:"base_url"`
	Keys           []string     `toml:"keys"`
	TimeoutSeconds int          `toml:"timeout_seconds"`
	Params         MetasoParams `toml:"params"`
}

type MetasoParams struct {
	Scope             string `toml:"scope"`
	Size              int    `toml:"size"`
	IncludeSummary    bool   `toml:"include_summary"`
	IncludeRawContent bool   `toml:"include_raw_content"`
	ConciseSnippet    bool   `toml:"concise_snippet"`
}

type SearxngConfig struct {
	BaseURL        string `toml:"base_url"`
	TimeoutSeconds int    `toml:"timeout_seconds"`
}

type TavilyConfig struct {
	BaseURL        string       `toml:"base_url"`
	MasterKey      string       `toml:"master_key"`
	TimeoutSeconds int          `toml:"timeout_seconds"`
	Params         TavilyParams `toml:"params"`
}

type TavilyParams struct {
	SearchDepth       string `toml:"search_depth"`
	MaxResults        int    `toml:"max_results"`
	Topic             string `toml:"topic"`
	TimeRange         string `toml:"time_range"`
	IncludeAnswer     bool   `toml:"include_answer"`
	IncludeRawContent bool   `toml:"include_raw_content"`
}

type OllamaConfig struct {
	BaseURL        string       `toml:"base_url"`
	APIKey         string       `toml:"api_key"`
	Keys           []string     `toml:"keys"`
	TimeoutSeconds int          `toml:"timeout_seconds"`
	Params         OllamaParams `toml:"params"`
}

type OllamaParams struct {
	MaxResults int `toml:"max_results"`
}

type GrokConfig struct {
	BaseURL        string `toml:"base_url"`
	APIKey         string `toml:"api_key"`
	Model          string `toml:"model"`
	TimeoutSeconds int    `toml:"timeout_seconds"`
	SystemPrompt   string `toml:"system_prompt"`
}

func Load(path string) (*Config, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("config path is required")
	}

	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var c Config
	if err := toml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("parse toml: %w", err)
	}

	applyDefaults(&c)
	if err := validate(&c); err != nil {
		return nil, err
	}
	return &c, nil
}

func applyDefaults(c *Config) {
	if strings.TrimSpace(c.Server.Addr) == "" {
		c.Server.Addr = "0.0.0.0:8080"
	}
	if c.Server.RequireAuthHeader == nil {
		v := true
		c.Server.RequireAuthHeader = &v
	}
	c.Server.AuthTokens = mergeUniqueStrings(c.Server.AuthTokens...)

	if strings.TrimSpace(c.Metaso.BaseURL) == "" {
		c.Metaso.BaseURL = "https://metaso.cn"
	}
	if strings.TrimSpace(c.Metaso.Params.Scope) == "" {
		c.Metaso.Params.Scope = "webpage"
	}
	if c.Metaso.Params.Size == 0 {
		c.Metaso.Params.Size = 10
	}
	if c.Metaso.TimeoutSeconds == 0 {
		c.Metaso.TimeoutSeconds = 20
	}

	if c.Searx.TimeoutSeconds == 0 {
		c.Searx.TimeoutSeconds = 15
	}

	if strings.TrimSpace(c.Tavily.BaseURL) == "" {
		c.Tavily.BaseURL = strings.TrimSpace(os.Getenv("TAVILY_API_URL"))
	}
	if strings.TrimSpace(c.Tavily.BaseURL) == "" {
		c.Tavily.BaseURL = "https://api.tavily.com"
	}
	if strings.TrimSpace(c.Tavily.MasterKey) == "" {
		c.Tavily.MasterKey = strings.TrimSpace(os.Getenv("TAVILY_MASTER_KEY"))
	}
	if strings.TrimSpace(c.Tavily.Params.SearchDepth) == "" {
		c.Tavily.Params.SearchDepth = "basic"
	}
	if c.Tavily.Params.MaxResults == 0 {
		c.Tavily.Params.MaxResults = 5
	}
	if strings.TrimSpace(c.Tavily.Params.Topic) == "" {
		c.Tavily.Params.Topic = "general"
	}
	if c.Tavily.TimeoutSeconds == 0 {
		c.Tavily.TimeoutSeconds = 20
	}

	if strings.TrimSpace(c.Ollama.BaseURL) == "" {
		c.Ollama.BaseURL = strings.TrimSpace(os.Getenv("OLLAMA_API_URL"))
	}
	if strings.TrimSpace(c.Ollama.BaseURL) == "" {
		c.Ollama.BaseURL = "https://ollama.com"
	}
	if len(c.Ollama.Keys) == 0 {
		c.Ollama.Keys = splitAndCleanList(os.Getenv("OLLAMA_API_KEYS"))
	}
	if strings.TrimSpace(c.Ollama.APIKey) == "" {
		c.Ollama.APIKey = strings.TrimSpace(os.Getenv("OLLAMA_API_KEY"))
	}
	c.Ollama.Keys = mergeUniqueStrings(append(append([]string(nil), c.Ollama.Keys...), c.Ollama.APIKey)...)
	if len(c.Ollama.Keys) > 0 {
		c.Ollama.APIKey = c.Ollama.Keys[0]
	}
	if c.Ollama.Params.MaxResults == 0 {
		c.Ollama.Params.MaxResults = 5
	}
	if c.Ollama.TimeoutSeconds == 0 {
		c.Ollama.TimeoutSeconds = 20
	}

	if strings.TrimSpace(c.Grok.BaseURL) == "" {
		c.Grok.BaseURL = strings.TrimSpace(os.Getenv("GROK_API_URL"))
	}
	if strings.TrimSpace(c.Grok.BaseURL) == "" {
		c.Grok.BaseURL = "https://api.x.ai"
	}
	if strings.TrimSpace(c.Grok.APIKey) == "" {
		c.Grok.APIKey = strings.TrimSpace(os.Getenv("GROK_API_KEY"))
	}
	if strings.TrimSpace(c.Grok.Model) == "" {
		c.Grok.Model = strings.TrimSpace(os.Getenv("GROK_MODEL"))
	}
	if strings.TrimSpace(c.Grok.Model) == "" {
		c.Grok.Model = "grok-4.1-fast"
	}
	if c.Grok.TimeoutSeconds == 0 {
		c.Grok.TimeoutSeconds = 30
	}

	if len(c.Keyword.Providers) == 0 {
		providers := make([]string, 0, 3)
		if len(c.Metaso.Keys) > 0 {
			providers = append(providers, "metaso")
		}
		if strings.TrimSpace(c.Searx.BaseURL) != "" {
			providers = append(providers, "searxng")
		}
		if strings.TrimSpace(c.Tavily.MasterKey) != "" {
			providers = append(providers, "tavily")
		}
		if len(c.Ollama.Keys) > 0 {
			providers = append(providers, "ollama")
		}
		c.Keyword.Providers = providers
	}

	if len(c.Semantic.Providers) == 0 && strings.TrimSpace(c.Grok.APIKey) != "" {
		c.Semantic.Providers = []string{"grok"}
	}
}

func validate(c *Config) error {
	if strings.TrimSpace(c.Server.Addr) == "" {
		return fmt.Errorf("server.addr is required")
	}
	if c.Keyword.MaxResults < 0 {
		return fmt.Errorf("keyword.max_results must be >= 0")
	}
	if c.Semantic.MaxResults < 0 {
		return fmt.Errorf("semantic.max_results must be >= 0")
	}
	if len(c.Keyword.Providers) == 0 && len(c.Semantic.Providers) == 0 {
		return fmt.Errorf("both keyword.providers and semantic.providers are empty and no providers could be inferred")
	}

	if err := validateProviders("keyword", c.Keyword.Providers, c); err != nil {
		return err
	}
	if err := validateProviders("semantic", c.Semantic.Providers, c); err != nil {
		return err
	}

	if c.Server.RequireAuthHeader == nil {
		return errors.New("server.require_auth_header is nil (internal error)")
	}
	return nil
}

func splitAndCleanList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		switch r {
		case ',', '\n', '\r', '\t', ' ':
			return true
		default:
			return false
		}
	})
	return mergeUniqueStrings(parts...)
}

func mergeUniqueStrings(values ...string) []string {
	merged := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		merged = append(merged, v)
	}
	return merged
}

func validateProviders(mode string, providers []string, c *Config) error {
	seen := map[string]bool{}
	for _, p := range providers {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		if seen[p] {
			return fmt.Errorf("%s.providers contains duplicate %q", mode, p)
		}
		seen[p] = true

		switch mode {
		case "keyword":
			switch p {
			case "metaso":
				if len(c.Metaso.Keys) == 0 {
					return fmt.Errorf("metaso.keys is required when using keyword provider metaso")
				}
			case "searxng":
				if strings.TrimSpace(c.Searx.BaseURL) == "" {
					return fmt.Errorf("searxng.base_url is required when using keyword provider searxng")
				}
			case "tavily":
				if strings.TrimSpace(c.Tavily.MasterKey) == "" {
					return fmt.Errorf("tavily.master_key is required when using keyword provider tavily")
				}
				if strings.TrimSpace(c.Tavily.BaseURL) == "" {
					return fmt.Errorf("tavily.base_url is required when using keyword provider tavily")
				}
			case "ollama":
				if len(c.Ollama.Keys) == 0 {
					return fmt.Errorf("ollama.api_key or ollama.keys is required when using keyword provider ollama")
				}
				if strings.TrimSpace(c.Ollama.BaseURL) == "" {
					return fmt.Errorf("ollama.base_url is required when using keyword provider ollama")
				}
			default:
				return fmt.Errorf("unknown keyword provider %q (supported: metaso,searxng,tavily,ollama)", p)
			}
		case "semantic":
			switch p {
			case "grok":
				if strings.TrimSpace(c.Grok.APIKey) == "" {
					return fmt.Errorf("grok.api_key is required when using semantic provider grok")
				}
				if strings.TrimSpace(c.Grok.BaseURL) == "" {
					return fmt.Errorf("grok.base_url is required when using semantic provider grok")
				}
			default:
				return fmt.Errorf("unknown semantic provider %q (supported: grok)", p)
			}
		default:
			return fmt.Errorf("unknown search mode %q", mode)
		}
	}
	return nil
}
