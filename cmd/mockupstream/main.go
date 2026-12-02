// Command mockupstream hosts the local model upstream that serves every
// parameter/rate-limit/timeout/security/upstream/structure sample.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"modelgateway/internal/mockupstream"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18081", "mock upstream listen address")
	flag.Parse()

	server := &http.Server{
		Addr:              *addr,
		Handler:           mockupstream.New().Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("mock upstream listening on http://%s", *addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("mock upstream stopped: %v", err)
	}
}
