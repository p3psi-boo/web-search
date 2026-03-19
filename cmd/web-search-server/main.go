package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"web-search/internal/config"
	"web-search/internal/grok"
	"web-search/internal/metaso"
	"web-search/internal/multisearch"
	"web-search/internal/ollama"
	"web-search/internal/searxng"
	"web-search/internal/server"
	"web-search/internal/tavily"
)

func main() {
	configPath := flag.String("config", defaultConfigPath(), "path to config.toml")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config %q: %v", *configPath, err)
	}

	keywordSearcher, keywordProviders := mustBuildKeywordSearcher(cfg)
	semanticSearcher, semanticProviders := mustBuildSemanticSearcher(cfg)

	h := server.New(
		keywordSearcher,
		semanticSearcher,
		server.WithAuthRequired(boolValue(cfg.Server.RequireAuthHeader, true)),
	)
	log.Printf(
		"web-search-server listening on %s (keyword=%s semantic=%s)",
		cfg.Server.Addr,
		keywordProviders,
		semanticProviders,
	)
	if err := http.ListenAndServe(cfg.Server.Addr, h); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}

func defaultConfigPath() string {
	if v := strings.TrimSpace(os.Getenv("WEB_SEARCH_CONFIG")); v != "" {
		return v
	}
	return "config.toml"
}

func mustBuildKeywordSearcher(cfg *config.Config) (server.Searcher, string) {
	return mustBuildSearcherGroup(cfg, "keyword", cfg.Keyword.Providers, cfg.Keyword.MaxResults)
}

func mustBuildSemanticSearcher(cfg *config.Config) (server.Searcher, string) {
	return mustBuildSearcherGroup(cfg, "semantic", cfg.Semantic.Providers, cfg.Semantic.MaxResults)
}

func mustBuildSearcherGroup(cfg *config.Config, mode string, providers []string, maxResults int) (server.Searcher, string) {
	if len(providers) == 0 {
		return nil, "disabled"
	}

	var (
		searchers []multisearch.Searcher
		names     []string
	)

	for _, provider := range providers {
		switch strings.ToLower(strings.TrimSpace(provider)) {
		case "metaso":
			opts := []metaso.Option{
				metaso.WithParams(metaso.Params{
					Scope:             cfg.Metaso.Params.Scope,
					Size:              cfg.Metaso.Params.Size,
					IncludeSummary:    cfg.Metaso.Params.IncludeSummary,
					IncludeRawContent: cfg.Metaso.Params.IncludeRawContent,
					ConciseSnippet:    cfg.Metaso.Params.ConciseSnippet,
				}),
				metaso.WithTimeout(time.Duration(cfg.Metaso.TimeoutSeconds) * time.Second),
			}

			if len(cfg.Metaso.Keys) > 1 {
				pool, err := metaso.NewPool(cfg.Metaso.Keys, cfg.Metaso.BaseURL, opts...)
				if err != nil {
					log.Fatalf("init %s metaso pool: %v", mode, err)
				}
				searchers = append(searchers, pool)
			} else {
				c, err := metaso.New(cfg.Metaso.Keys[0], cfg.Metaso.BaseURL, opts...)
				if err != nil {
					log.Fatalf("init %s metaso client: %v", mode, err)
				}
				searchers = append(searchers, c)
			}
			names = append(names, "metaso")

		case "searxng":
			c, err := searxng.New(
				cfg.Searx.BaseURL,
				searxng.WithTimeout(time.Duration(cfg.Searx.TimeoutSeconds)*time.Second),
			)
			if err != nil {
				log.Fatalf("init %s searxng client: %v", mode, err)
			}
			searchers = append(searchers, c)
			names = append(names, "searxng")

		case "tavily":
			c, err := tavily.New(
				cfg.Tavily.MasterKey,
				cfg.Tavily.BaseURL,
				tavily.WithParams(tavily.Params{
					SearchDepth:       cfg.Tavily.Params.SearchDepth,
					MaxResults:        cfg.Tavily.Params.MaxResults,
					Topic:             cfg.Tavily.Params.Topic,
					TimeRange:         cfg.Tavily.Params.TimeRange,
					IncludeAnswer:     cfg.Tavily.Params.IncludeAnswer,
					IncludeRawContent: cfg.Tavily.Params.IncludeRawContent,
				}),
				tavily.WithTimeout(time.Duration(cfg.Tavily.TimeoutSeconds)*time.Second),
			)
			if err != nil {
				log.Fatalf("init %s tavily client: %v", mode, err)
			}
			searchers = append(searchers, c)
			names = append(names, "tavily")

		case "ollama":
			c, err := ollama.New(
				cfg.Ollama.APIKey,
				cfg.Ollama.BaseURL,
				ollama.WithParams(ollama.Params{
					MaxResults: cfg.Ollama.Params.MaxResults,
				}),
				ollama.WithTimeout(time.Duration(cfg.Ollama.TimeoutSeconds)*time.Second),
			)
			if err != nil {
				log.Fatalf("init %s ollama client: %v", mode, err)
			}
			searchers = append(searchers, c)
			names = append(names, "ollama")

		case "grok":
			c, err := grok.New(
				cfg.Grok.APIKey,
				cfg.Grok.BaseURL,
				grok.WithModel(cfg.Grok.Model),
				grok.WithTimeout(time.Duration(cfg.Grok.TimeoutSeconds)*time.Second),
				grok.WithSystemPrompt(cfg.Grok.SystemPrompt),
			)
			if err != nil {
				log.Fatalf("init %s grok client: %v", mode, err)
			}
			searchers = append(searchers, c)
			names = append(names, "grok")

		default:
			log.Fatalf("unknown %s provider %q", mode, provider)
		}
	}

	if len(searchers) == 1 {
		return searchers[0], names[0]
	}

	m, err := multisearch.New(
		searchers,
		multisearch.WithMaxResults(maxResults),
		multisearch.WithOnError(func(err error) {
			log.Printf("%s upstream search error: %v", mode, err)
		}),
	)
	if err != nil {
		log.Fatalf("build %s multi searcher: %v", mode, err)
	}

	return m, strings.Join(names, "+")
}

func boolValue(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}
