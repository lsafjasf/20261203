// Command redactd serves the field-level redaction pipeline, audit trail and
// call-chain page using only the Go standard library.
package main

import (
	"flag"
	"log"
	"net/http"

	"redactd/internal/server"
	"redactd/internal/store"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8420", "listen address")
	dataDir := flag.String("data", "data", "directory for JSON state files")
	webDir := flag.String("web", "web", "directory with the call-chain page")
	flag.Parse()

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	srv := server.New(st, *webDir)
	log.Printf("redactd listening on http://%s (data: %s)", *addr, *dataDir)
	log.Fatal(http.ListenAndServe(*addr, srv.Handler()))
}
