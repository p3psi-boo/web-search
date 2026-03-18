set shell := ["bash", "-cu"]

# Run all tests
@test:
	CGO_ENABLED=0 go test ./...

# Format Go code
@fmt:
	gofmt -w ./cmd ./internal

# Run the server (requires SEARXNG_BASE_URL)
@run-server:
	: "${SEARXNG_BASE_URL:?SEARXNG_BASE_URL is required}"
	CGO_ENABLED=0 PORT="${PORT:-8080}" go run ./cmd/web-search-server

# Run the server in a detached tmux session named `web-search-server`
@run-server-tmux:
	: "${SEARXNG_BASE_URL:?SEARXNG_BASE_URL is required}"
	tmux has-session -t web-search-server 2>/dev/null && tmux kill-session -t web-search-server || true
	tmux new-session -d -s web-search-server bash -lc 'CGO_ENABLED=0 SEARXNG_BASE_URL='"'"${SEARXNG_BASE_URL}"'"' PORT='"'"${PORT:-8080}"'"' go run ./cmd/web-search-server'

@stop-server-tmux:
	tmux has-session -t web-search-server 2>/dev/null && tmux kill-session -t web-search-server || true

# Search via the server
@search query:
	: "${USER_TOKEN:?USER_TOKEN is required}"
	CGO_ENABLED=0 WEB_SEARCH_SERVER_URL="${WEB_SEARCH_SERVER_URL:-http://127.0.0.1:8080}" \
		go run ./cmd/web-search "{{query}}"
