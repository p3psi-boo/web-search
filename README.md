# web-search

A unified web search aggregation service written in Go. It provides a HTTP API and CLI client for keyword search, semantic search, and web content extraction.

## Features

- **Keyword Search**: Aggregate results from multiple search engines (Metaso, SearXNG, Tavily, Ollama) in parallel with automatic deduplication
- **Semantic Search**: AI-powered search via Grok
- **Web Reader**: Fetch and convert web pages to markdown/plain text
- **Flexible Data Format**: Supports both TOON (compact binary) and JSON for request/response
- **Authentication**: Bearer token authentication for API access
- **Key Pool**: API key rotation with failover support for rate limiting and high availability

## Quick Start

### Prerequisites

- Go 1.23+
- [Just](https://github.com/casey/just) (task runner)
- (Optional) [Nix](https://nixos.org/) with flakes for development environment

### Configuration

1. Copy the example config and edit:

```bash
cp config.example.toml config.toml
```

2. Edit `config.toml` and fill in your API keys:

```toml
[metaso]
keys = ["mk-your-key-1", "mk-your-key-2"]

[tavily]
master_key = "tvly-your-key"

[ollama]
keys = ["ollama-your-key"]

[grok]
api_key = "xai-your-key"
```

### Running

Start the server:

```bash
just run-server
# or with custom config
CONFIG=/path/to/config.toml just run-server
```

Run in a detached tmux session:

```bash
just run-server-tmux
```

Stop the tmux session:

```bash
just stop-server-tmux
```

### CLI Usage

```bash
# Keyword search (defaults to keyword mode)
just search "your search query"

# Semantic search
just semantic-search "your search query"

# Or use the CLI directly
USER_TOKEN=your-token web-search keyword "golang best practices"
USER_TOKEN=your-token web-search semantic "explain quantum computing"
USER_TOKEN=your-token web-search read https://example.com/article
```

#### CLI Client Config (XDG)

`web-search` supports client config lookup in this order:

1. `--config /path/to/client.toml`
2. `WEB_SEARCH_CLIENT_CONFIG`
3. `$XDG_CONFIG_HOME/web-search/client.toml` (fallback: `~/.config/web-search/client.toml`)

Runtime env vars still win over file values: `USER_TOKEN` and `WEB_SEARCH_SERVER_URL`.

For keyword search, the CLI uses TOON only when `server_url` points to a loopback address such as `127.0.0.1` or `localhost`. Remote servers default to JSON because some HTTP frontends do not reliably handle TOON responses over Go's default client path.

Example `~/.config/web-search/client.toml`:

```toml
[client]
user_token = "your-token"
server_url = "http://127.0.0.1:8080"
```

## API Endpoints

### `POST /search/keyword`

Keyword search across configured providers.

**Request:**

```json
{
  "query": "search terms",
  "mode": "fast",           // "fast" returns on first success, "full" waits for all
  "depth": "basic",         // "basic" or "advanced" (provider-specific)
  "max_results": 10,
  "topic": "general",       // "general", "news", "finance"
  "time_range": "month",    // "day", "week", "month", "year"
  "include_answer": false,
  "include_raw": false
}
```

**Response:**

```json
{
  "results": [
    {
      "title": "Result Title",
      "url": "https://example.com",
      "snippet": "Brief description...",
      "source": "metaso"
    }
  ]
}
```

### `POST /search/semantic`

AI-powered semantic search via Grok.

**Request:**

```json
{
  "query": "search query",
  "platform": "optional platform hint",
  "model": "optional model override"
}
```

### `GET /read?url=<url>`

Fetch a URL and return its content as markdown/plain text.

## Configuration Reference

### Server Settings

```toml
[server]
addr = "0.0.0.0:8080"
require_auth_header = true
auth_tokens = ["your-secret-token"]
```

### Search Settings

```toml
[keyword]
providers = ["metaso", "searxng", "tavily", "ollama"]  # Order affects result ranking
max_results = 0  # 0 = no limit

[semantic]
providers = ["grok"]
max_results = 0
```

### Provider Settings

Each provider has its own configuration section:

```toml
[metaso]
base_url = "https://metaso.cn"
keys = ["key1", "key2"]  # Multiple keys enable round-robin + failover
timeout_seconds = 20

[metaso.params]
scope = "webpage"
size = 10
include_summary = false
include_raw_content = false
concise_snippet = false

[searxng]
base_url = "http://127.0.0.1:8888"
timeout_seconds = 15

[tavily]
base_url = "https://api.tavily.com"
master_key = "tvly-xxx"
timeout_seconds = 20

[tavily.params]
search_depth = "basic"
max_results = 5
topic = "general"
include_answer = false
include_raw_content = false

[ollama]
base_url = "https://ollama.com"
keys = ["key1", "key2"]
timeout_seconds = 20

[ollama.params]
max_results = 5

[grok]
base_url = "https://api.x.ai"
api_key = "xai-xxx"
model = "grok-4.1-fast"
timeout_seconds = 30
# system_prompt = "optional custom prompt"
```

## Development

### With Nix

```bash
nix develop
```

This provides Go, just, gopls, delve, and other development tools.

### Commands

```bash
# Run tests
just test

# Format code
just fmt

# Run server
just run-server
```

## Project Structure

```
.
├── cmd/
│   ├── web-search-server/   # HTTP server
│   └── web-search/           # CLI client
├── internal/
│   ├── api/                  # API types (Request/Response)
│   ├── config/               # Configuration loading
│   ├── grok/                 # Grok client
│   ├── metaso/               # Metaso client + key pool
│   ├── ollama/               # Ollama client + key pool
│   ├── searxng/              # SearXNG client
│   ├── tavily/               # Tavily client
│   ├── multisearch/          # Multi-provider aggregation
│   ├── reader/               # Web content reader
│   └── server/               # HTTP server implementation
├── config.example.toml       # Example configuration
├── flake.nix                 # Nix flake for dev environment
└── justfile                 # Task definitions
```

## License

MIT
