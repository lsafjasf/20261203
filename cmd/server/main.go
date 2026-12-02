package main

import (
	"flag"
	"log"
	"net/http"

	"briefing/internal/api"
	"briefing/internal/briefing"
	"briefing/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataPath := flag.String("data", "data/briefing.json", "briefing JSON file path")
	webDir := flag.String("web", "web", "static frontend directory")
	flag.Parse()

	st, err := store.New(*dataPath)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	svc := briefing.NewService(st)

	mux := http.NewServeMux()
	api.New(svc, st).Register(mux)
	mux.Handle("GET /", http.FileServer(http.Dir(*webDir)))

	log.Printf("management briefing server listening on %s (data=%s)", *addr, *dataPath)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
