set shell := ["bash", "-cu"]

# Run all tests
@test:
	CGO_ENABLED=0 go test ./...

# Format Go code
@fmt:
	gofmt -w ./cmd ./internal

# Run the server (requires a config.toml)
@run-server:
	CONFIG="${CONFIG:-config.toml}"
	if [[ ! -f "$CONFIG" ]]; then echo "config not found: $CONFIG (set CONFIG=... or create config.toml)"; exit 1; fi
	CGO_ENABLED=0 go run ./cmd/web-search-server -config "$CONFIG"

# Run the server in a detached tmux session named `web-search-server`
@run-server-tmux:
	CONFIG="${CONFIG:-config.toml}"
	if [[ ! -f "$CONFIG" ]]; then echo "config not found: $CONFIG (set CONFIG=... or create config.toml)"; exit 1; fi
	tmux has-session -t web-search-server 2>/dev/null && tmux kill-session -t web-search-server || true
	tmux new-session -d -s web-search-server bash -lc "CGO_ENABLED=0 go run ./cmd/web-search-server -config \"$CONFIG\""

@stop-server-tmux:
	tmux has-session -t web-search-server 2>/dev/null && tmux kill-session -t web-search-server || true

# Keyword search via the server
@search query:
	: "${USER_TOKEN:?USER_TOKEN is required}"
	CGO_ENABLED=0 WEB_SEARCH_SERVER_URL="${WEB_SEARCH_SERVER_URL:-http://127.0.0.1:8080}" \
		go run ./cmd/web-search keyword "{{query}}"

# Semantic search via the server
@semantic-search query:
	: "${USER_TOKEN:?USER_TOKEN is required}"
	CGO_ENABLED=0 WEB_SEARCH_SERVER_URL="${WEB_SEARCH_SERVER_URL:-http://127.0.0.1:8080}" \
		go run ./cmd/web-search semantic "{{query}}"
