package main

import (
	"flag"
	"log"
	"net/http"

	"handoff/internal/handoff"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data", "data", "directory for JSON state files")
	webDir := flag.String("web", "web", "directory with the static panel")
	flag.Parse()
	store, err := handoff.NewStore(*dataDir)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	srv := handoff.NewServer(store, *webDir)
	log.Printf("handoff service listening on %s (data=%s web=%s)", *addr, *dataDir, *webDir)
	log.Fatal(http.ListenAndServe(*addr, srv))
}
