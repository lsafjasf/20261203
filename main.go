package main

import (
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	defaultAddr := envOrDefault("HTTP_ADDR", ":8080")
	defaultData := envOrDefault("DATA_DIR", "./data")
	seedDefault := os.Getenv("SEED_DEMO") != "false" && os.Getenv("SEED_DEMO") != "0"

	addr := flag.String("addr", defaultAddr, "HTTP listen address")
	dataDir := flag.String("data", defaultData, "JSON data directory")
	seedDemo := flag.Bool("seed", seedDefault, "seed demo feedback when the store is empty")
	privacySalt := flag.String("privacy-salt", os.Getenv("PRIVACY_SALT"), "HMAC salt for subject pseudonyms")
	flag.Parse()

	store, err := OpenStore(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	if err := store.PersistAll(); err != nil {
		log.Fatalf("initialize JSON files: %v", err)
	}

	service := NewService(store, NewCleaner(*privacySalt))
	if *seedDemo && len(store.Samples) == 0 {
		if err := SeedDemo(service); err != nil {
			log.Printf("seed demo data failed: %v", err)
		}
	}

	server := &http.Server{
		Addr:              *addr,
		Handler:           NewServer(service).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("feedback evaluation console starting at http://localhost%s (data=%s)", *addr, *dataDir)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server: %v", err)
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
