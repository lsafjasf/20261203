// Command server runs the issue-to-story-card service.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"storycards/internal/httpapi"
	"storycards/internal/seed"
	"storycards/internal/service"
	"storycards/internal/store"
)

func main() {
	dataDir := flag.String("data", envOr("DATA_DIR", "data"), "directory for JSON data files")
	staticDir := flag.String("static", envOr("STATIC_DIR", "web"), "directory for HTML/JS assets")
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP listen address")
	flag.Parse()

	st, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	svc := service.New(st, *staticDir)
	if err := seed.Ensure(svc, *dataDir); err != nil {
		log.Fatalf("seed data: %v", err)
	}

	api := httpapi.New(svc)
	log.Printf("listening on %s (data=%s static=%s)", *addr, *dataDir, *staticDir)
	if err := http.ListenAndServe(*addr, api.Handler()); err != nil {
		log.Fatal(err)
	}
}

func envOr(key, def string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return def
}
