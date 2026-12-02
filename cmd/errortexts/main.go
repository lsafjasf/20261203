// Command errortexts runs the error-text management service. It depends only
// on the Go 1.24 standard library and persists everything as JSON files.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"errortexts/internal/httpapi"
	"errortexts/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data", "data", "directory for JSON data files")
	flag.Parse()

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	handler := httpapi.NewServer(st)

	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("error-text service listening on %s (data dir: %s)", *addr, *dataDir)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
