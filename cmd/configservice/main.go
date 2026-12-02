// Command configservice runs the dependency-graph configuration impact
// service. It uses only the Go 1.24 standard library for HTTP and storage.
package main

import (
	"flag"
	"log"
	"net/http"

	"configservice/internal/httpapi"
	"configservice/internal/service"
	"configservice/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory for JSON state files")
	staticDir := flag.String("static", "web/static", "directory for the native HTML/JS diff page")
	flag.Parse()

	fileStore, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	svc := service.New(fileStore)
	if err := svc.SeedIfEmpty(); err != nil {
		log.Fatalf("seed store: %v", err)
	}

	mux := http.NewServeMux()
	httpapi.New(svc).Routes(mux, *staticDir)

	log.Printf("configservice listening on %s (state in %s)", *addr, *dataDir)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatalf("http server: %v", err)
	}
}
