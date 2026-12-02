// Command appealguard runs the content-safety appeal service: Go 1.24 standard
// library HTTP server, native HTML/JavaScript appeal page, JSON file store.
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"appealguard/internal/moderation"
	"appealguard/internal/service"
	"appealguard/internal/store"
	"appealguard/internal/web"
)

//go:embed data/rules.json
var rulesSeed []byte

//go:embed all:web
var webAssets embed.FS

func main() {
	defaultAddr := ":8080"
	if v := os.Getenv("APPEAL_ADDR"); v != "" {
		defaultAddr = v
	} else if p := os.Getenv("PORT"); p != "" {
		if strings.HasPrefix(p, ":") {
			defaultAddr = p
		} else {
			defaultAddr = ":" + p
		}
	}
	addr := flag.String("addr", defaultAddr, "HTTP listen address")
	dataDir := flag.String("data", envOr("APPEAL_DATA_DIR", "data"), "JSON data directory")
	flag.Parse()

	st, err := store.New(*dataDir, rulesSeed)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	svc := service.New(st, moderation.New())
	if err := svc.SeedIfEmpty(false); err != nil {
		log.Fatalf("seed: %v", err)
	}

	staticFS, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatalf("static fs: %v", err)
	}
	handler := web.New(svc, staticFS).Handler()

	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("appealguard listening on http://localhost%s (data=%s)", *addr, *dataDir)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
