// Command toolconfirm runs the tool-confirmation HTTP service.
//
// It serves the native confirmation page and JSON API, reuses pending
// confirmations for concurrent identical submissions, and archives plan
// hashes together with execution results in a JSON file.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"toolconfirm/internal/archive"
	"toolconfirm/internal/confirm"
	"toolconfirm/internal/server"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	archivePath := flag.String("archive", "data/archive.json", "JSON archive path")
	ttl := flag.Duration("ttl", confirm.DefaultTTL, "approval lifetime")
	sweepInterval := flag.Duration("sweep", 30*time.Second, "expiry sweeper interval")
	flag.Parse()

	archiver, err := archive.Open(*archivePath)
	if err != nil {
		log.Fatalf("open archive: %v", err)
	}

	store := confirm.NewStore(archiver, nil).WithTTL(*ttl)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.New(store).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go runSweeper(ctx, store, *sweepInterval)

	go func() {
		log.Printf("toolconfirm listening on %s (archive: %s, ttl: %s)", *addr, archiver.Path(), *ttl)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Print("shutdown signal received")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}

func runSweeper(ctx context.Context, store *confirm.Store, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if flushed := store.ExpirePending(ctx); flushed > 0 {
				log.Printf("sweeper expired %d confirmation(s)", flushed)
			}
		}
	}
}
