package main

import (
	"log"
	"net/http"
	"os"
)

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func main() {
	addr := envOr("ADDR", ":8080")
	dataDir := envOr("DATA_DIR", "data")

	store := NewStore(dataDir)
	if err := store.Load(); err != nil {
		log.Fatalf("load JSON store: %v", err)
	}
	svc := NewService(store)
	if store.Course.ID == "" && len(store.Chapters) == 0 {
		if err := svc.SeedDemo(); err != nil {
			log.Fatalf("seed demo course: %v", err)
		}
	}

	log.Printf("course orchestrator listening on %s; JSON data dir: %s", addr, dataDir)
	log.Fatal(http.ListenAndServe(addr, newServer(svc, dataDir)))
}
