package api

const ContentTypeTOON = "application/toon"

// SearchRequest is sent by the CLI client to the server.
type SearchRequest struct {
	Query         string `json:"query" toon:"query"`
	Mode          string `json:"mode,omitempty" toon:"mode,omitempty"`
	Platform      string `json:"platform,omitempty" toon:"platform,omitempty"`
	Model         string `json:"model,omitempty" toon:"model,omitempty"`
	Depth         string `json:"depth,omitempty" toon:"depth,omitempty"`
	MaxResults    int    `json:"max_results,omitempty" toon:"max_results,omitempty"`
	Topic         string `json:"topic,omitempty" toon:"topic,omitempty"`
	TimeRange     string `json:"time_range,omitempty" toon:"time_range,omitempty"`
	IncludeAnswer bool   `json:"include_answer,omitempty" toon:"include_answer,omitempty"`
	IncludeRaw    bool   `json:"include_raw,omitempty" toon:"include_raw,omitempty"`
}

// Result is the normalized search result returned by the server.
type Result struct {
	Title   string `json:"title" toon:"title"`
	URL     string `json:"url" toon:"url"`
	Snippet string `json:"snippet,omitempty" toon:"snippet,omitempty"`
	Source  string `json:"source,omitempty" toon:"source,omitempty"`
}

// SearchResponse is returned by the server.
type SearchResponse struct {
	Results []Result `json:"results" toon:"results"`
}

// ErrorResponse is a minimal error payload.
type ErrorResponse struct {
	Error string `json:"error" toon:"error"`
}
