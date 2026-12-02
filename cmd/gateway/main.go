// Command gateway runs the model gateway: it classifies upstream responses,
// binds retry safety to the single final category, retries only version-safe
// failures and writes JSON disposition records.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"modelgateway/internal/gateway"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18080", "gateway listen address")
	upstream := flag.String("upstream", "http://127.0.0.1:18081", "mock upstream base URL")
	dataDir := flag.String("data", "./data", "directory for JSON records and manual queue")
	maxAttempts := flag.Int("max-attempts", 4, "maximum upstream attempts including the first")
	baseBackoff := flag.Duration("base-backoff", 120*time.Millisecond, "initial retry backoff")
	attemptTimeout := flag.Duration("attempt-timeout", 3*time.Second, "per-attempt timeout")
	overallTimeout := flag.Duration("overall-timeout", 15*time.Second, "whole-request timeout")
	flag.Parse()

	cfg := gateway.Config{
		MaxAttempts:    *maxAttempts,
		BaseBackoff:    *baseBackoff,
		MaxBackoff:     2 * time.Second,
		AttemptTimeout: *attemptTimeout,
		OverallTimeout: *overallTimeout,
	}
	if err := cfg.Validate(); err != nil {
		log.Fatalf("invalid config: %v", err)
	}

	store, err := gateway.NewStore(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	client := gateway.NewClient(gateway.ClientConfig{
		BaseURL:        *upstream,
		AttemptTimeout: *attemptTimeout,
	})
	engine := gateway.NewEngine(client, store, cfg)
	server := gateway.NewServer(engine, store)

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("gateway listening on http://%s (upstream=%s data=%s)", *addr, *upstream, *dataDir)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("gateway stopped: %v", err)
	}
}
