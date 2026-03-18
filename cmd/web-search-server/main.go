package main

import (
	"log"
	"net/http"
	"os"

	"web-search/internal/searxng"
	"web-search/internal/server"
)

func main() {
	baseURL := os.Getenv("SEARXNG_BASE_URL")
	client, err := searxng.New(baseURL)
	if err != nil {
		log.Fatalf("invalid SEARXNG_BASE_URL: %v", err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := "0.0.0.0:" + port

	h := server.New(client)
	log.Printf("web-search-server listening on %s", addr)
	if err := http.ListenAndServe(addr, h); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
