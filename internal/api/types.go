package api

// SearchRequest is sent by the CLI client to the server.
type SearchRequest struct {
	Query         string `json:"query"`
	Mode          string `json:"mode,omitempty"`
	Platform      string `json:"platform,omitempty"`
	Model         string `json:"model,omitempty"`
	Depth         string `json:"depth,omitempty"`
	MaxResults    int    `json:"max_results,omitempty"`
	Topic         string `json:"topic,omitempty"`
	TimeRange     string `json:"time_range,omitempty"`
	IncludeAnswer bool   `json:"include_answer,omitempty"`
	IncludeRaw    bool   `json:"include_raw,omitempty"`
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
