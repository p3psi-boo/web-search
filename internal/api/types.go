package api

// SearchRequest is sent by the CLI client to the server.
type SearchRequest struct {
	Query    string `json:"query"`
	Platform string `json:"platform,omitempty"`
	Model    string `json:"model,omitempty"`
}

// Result is the normalized search result returned by the server.
type Result struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet,omitempty"`
	Source  string `json:"source,omitempty"`
}

// SearchResponse is returned by the server.
type SearchResponse struct {
	Results []Result `json:"results"`
}

// ErrorResponse is a minimal JSON error payload.
type ErrorResponse struct {
	Error string `json:"error"`
}
