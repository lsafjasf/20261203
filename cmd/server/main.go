// 合同分派服务：Go 1.24 标准库实现，无第三方依赖。
package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"contractdispatch/internal/assign"
	"contractdispatch/internal/httpapi"
	"contractdispatch/internal/seed"
	"contractdispatch/internal/store"
)

func main() {
	dataDir := env("DATA_DIR", filepath.Join("data"))
	webDir := env("WEB_DIR", filepath.Join("web"))
	addr := env("ADDR", ":8080")

	st, err := store.New(dataDir)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	now := func() time.Time { return time.Now() }
	engine := assign.NewEngine(st, now)

	if seeded, err := seed.Ensure(st, filepath.Join(dataDir, ".seeded")); err != nil {
		log.Fatalf("seed: %v", err)
	} else if seeded {
		log.Println("seeded initial reviewers")
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", httpapi.New(engine, st))
	mux.Handle("/", http.FileServer(http.Dir(webDir)))

	log.Printf("contract dispatch server listening on %s (data=%s)", addr, dataDir)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
