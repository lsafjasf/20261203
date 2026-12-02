// Command server runs the code-review finding service: a standard-library
// HTTP API plus the native HTML/JavaScript review page, with all state in a
// single JSON file.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"codereview/internal/api"
	"codereview/internal/scanner"
	"codereview/internal/store"
	"codereview/internal/suggest"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataFile := flag.String("data", "data/store.json", "JSON state file")
	sourceDir := flag.String("source", "testdata/src", "source tree to scan")
	threadDir := flag.String("threads", "testdata/threads", "review thread JSON directory")
	webDir := flag.String("web", "web", "static review page directory")
	workers := flag.Int("workers", 0, "concurrent scan workers (default: GOMAXPROCS)")
	flag.Parse()

	st, err := store.New(*dataFile)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	mockSuggester := suggest.New()
	st.WithSuggester(mockSuggester)

	sc := scanner.New(scanner.Config{
		SourceDir: *sourceDir,
		ThreadDir: *threadDir,
		Workers:   *workers,
	}, st, mockSuggester)

	server := api.New(st, sc, *webDir)
	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("code review service listening on %s (data=%s source=%s threads=%s)",
		*addr, *dataFile, *sourceDir, *threadDir)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}
