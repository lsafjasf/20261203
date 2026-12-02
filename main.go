package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"feedbackmerge/internal/server"
	"feedbackmerge/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory for JSON storage")
	flag.Parse()

	st := store.New(*dataDir)
	if err := store.SeedIfEmpty(st); err != nil {
		log.Fatalf("seed: %v", err)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.New(st).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("feedback merge service listening on %s (data dir %s)", *addr, *dataDir)
	log.Fatal(srv.ListenAndServe())
}
