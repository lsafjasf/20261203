package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

//go:embed web/*
var embeddedWeb embed.FS

var webContent fs.FS

func init() {
	var err error
	webContent, err = fs.Sub(embeddedWeb, "web")
	if err != nil {
		panic(err)
	}
}

func main() {
	statePath := os.Getenv("STATE_FILE")
	if statePath == "" {
		statePath = "data/state.json"
	}
	store, err := NewStore(statePath)
	if err != nil {
		log.Fatal(err)
	}
	service := NewService(store)
	handler := NewHandler(service)
	address := ":" + envOrDefault("PORT", "8090")
	server := &http.Server{
		Addr:              address,
		Handler:           logRequests(handler.Routes()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		log.Printf("incident response service listening on http://localhost%s (state: %s)", address, statePath)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}
