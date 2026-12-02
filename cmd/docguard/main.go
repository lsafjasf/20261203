// Command docguard runs the standard-library-only document quarantine and
// manual-review service.
package main

import (
	"log"
	"net/http"
	"os"

	"docguard/internal/server"
	"docguard/internal/store"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	dataPath := env("DOCGUARD_DATA", "data/records.json")
	addr := env("DOCGUARD_ADDR", ":8080")

	st, err := store.Open(dataPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	srv := server.New(st)

	log.Printf("docguard listening on %s (data=%s)", addr, dataPath)
	if err := http.ListenAndServe(addr, srv.Mux); err != nil {
		log.Fatalf("server: %v", err)
	}
}
