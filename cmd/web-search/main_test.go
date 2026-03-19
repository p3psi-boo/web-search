package main

import (
	"testing"

	"github.com/toon-format/toon-go"

	"web-search/internal/api"
)

func TestParseCommand(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantCmd string
		wantLen int
	}{
		{name: "default keyword", args: []string{"golang"}, wantCmd: "keyword", wantLen: 1},
		{name: "keyword", args: []string{"keyword", "golang"}, wantCmd: "keyword", wantLen: 1},
		{name: "semantic", args: []string{"semantic", "golang"}, wantCmd: "semantic", wantLen: 1},
		{name: "read", args: []string{"read", "https://example.com"}, wantCmd: "read", wantLen: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotCmd, gotArgs := parseCommand(tt.args)
			if gotCmd != tt.wantCmd {
				t.Fatalf("got command %q want %q", gotCmd, tt.wantCmd)
			}
			if len(gotArgs) != tt.wantLen {
				t.Fatalf("got %d args want %d", len(gotArgs), tt.wantLen)
			}
		})
	}
}

func TestShouldUseTOON(t *testing.T) {
	if !shouldUseTOON("keyword", false) {
		t.Fatalf("expected keyword search to use TOON by default")
	}
	if shouldUseTOON("keyword", true) {
		t.Fatalf("expected --json to disable TOON for keyword search")
	}
	if shouldUseTOON("semantic", false) {
		t.Fatalf("expected semantic search to keep using JSON")
	}
	if shouldUseTOON("read", false) {
		t.Fatalf("expected read to avoid TOON request encoding")
	}
}

func TestEncodeRequestJSON(t *testing.T) {
	b, contentType, err := encodeRequest(api.SearchRequest{Query: "golang"}, false)
	if err != nil {
		t.Fatalf("encodeRequest: %v", err)
	}
	if contentType != "application/json" {
		t.Fatalf("unexpected content type: %q", contentType)
	}
	if len(b) == 0 || b[0] != '{' {
		t.Fatalf("expected JSON payload, got %q", string(b))
	}
}

func TestEncodeRequestTOON(t *testing.T) {
	req := api.SearchRequest{
		Query:         "golang",
		Mode:          "fast",
		Depth:         "advanced",
		MaxResults:    5,
		Topic:         "news",
		TimeRange:     "week",
		IncludeAnswer: true,
		IncludeRaw:    true,
	}

	b, contentType, err := encodeRequest(req, true)
	if err != nil {
		t.Fatalf("encodeRequest: %v", err)
	}
	if contentType != api.ContentTypeTOON {
		t.Fatalf("unexpected content type: %q", contentType)
	}

	var decoded api.SearchRequest
	if err := toon.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("decode TOON payload: %v", err)
	}
	if decoded != req {
		t.Fatalf("decoded request mismatch: got %#v want %#v", decoded, req)
	}
}
