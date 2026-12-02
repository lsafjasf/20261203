// Command branchd serves the session-branch graph using only the Go 1.24
// standard library and persists every state change to local JSON files.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"branchd/internal/httpapi"
	"branchd/internal/service"
	"branchd/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("BRANCHD_ADDR", ":8080"), "HTTP listen address")
	dataDir := flag.String("data", envOr("BRANCHD_DATA", "./data"), "JSON data directory")
	webDir := flag.String("web", envOr("BRANCHD_WEB", "./web"), "static web assets directory")
	seed := flag.Bool("seed", true, "seed demo data when the data directory is empty")
	flag.Parse()

	absWeb, err := filepath.Abs(*webDir)
	if err != nil {
		log.Fatalf("resolve web dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(absWeb, "index.html")); err != nil {
		log.Printf("warning: web assets not found under %s", absWeb)
	}

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	svc := service.New(st)

	if *seed && len(st.Sessions.All()) == 0 {
		if err := seedDemo(svc); err != nil {
			log.Fatalf("seed demo data: %v", err)
		}
		log.Printf("demo data seeded under %s", *dataDir)
	}

	server := httpapi.NewServer(svc, absWeb)
	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("branchd listening on %s (data=%s)", *addr, *dataDir)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("http server: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
