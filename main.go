package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"rulecraft/internal/store"
	"rulecraft/internal/webapp"
)

//go:embed web
var webAssets embed.FS

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP listen address")
	dataDir := flag.String("data", envOr("DATA_DIR", "./data"), "JSON archive directory")
	flag.Parse()

	ruleStore, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	assets, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatalf("load web assets: %v", err)
	}

	mux := http.NewServeMux()
	webapp.New(ruleStore).Register(mux)
	mux.Handle("GET /", http.FileServer(http.FS(assets)))

	server := &http.Server{
		Addr:              *addr,
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Rulecraft listening on http://localhost%s (data: %s)", *addr, *dataDir)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("Referrer-Policy", "same-origin")
		writer.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(writer, request)
	})
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
