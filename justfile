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
	PORT="${PORT:-8080}" go run ./cmd/web-search-server

# Search via the server
@search query:
	: "${USER_TOKEN:?USER_TOKEN is required}"
	WEB_SEARCH_SERVER_URL="${WEB_SEARCH_SERVER_URL:-http://127.0.0.1:8080}" \
		go run ./cmd/web-search "{{query}}"
