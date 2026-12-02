package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"

	"tablemerge/internal/api"
	"tablemerge/internal/store"
)

//go:embed web
var webFS embed.FS

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory for JSON artifacts")
	flag.Parse()

	st := store.New(*dataDir)
	srv := api.New(st)

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", srv.Handler())
	mux.Handle("/", http.FileServerFS(static))

	log.Printf("table merge server listening on %s (data dir: %s)", *addr, *dataDir)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
