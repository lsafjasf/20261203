package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"example.com/codexplain/internal/httpapi"
	"example.com/codexplain/internal/service"
)

func main() {
	addr := flag.String("addr", envOr("CODEXPLAIN_ADDR", ":8080"), "HTTP listen address")
	workspace := flag.String("workspace", envOr("CODEXPLAIN_WORKSPACE", "./demo"), "Go workspace to analyze")
	statePath := flag.String("state", envOr("CODEXPLAIN_STATE", "./data/state.json"), "JSON state file")
	flag.Parse()

	absoluteRoot, err := filepath.Abs(*workspace)
	if err != nil {
		exit("resolve workspace", err)
	}
	absoluteState, err := filepath.Abs(*statePath)
	if err != nil {
		exit("resolve state path", err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	svc, err := service.Open(absoluteRoot, absoluteState)
	if err != nil {
		exit("open service", err)
	}

	server := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(svc, logger).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errs := make(chan error, 1)
	go func() {
		logger.Info("codexplain ready", "url", fmt.Sprintf("http://localhost%s", *addr),
			"workspace", absoluteRoot, "state", absoluteState)
		errs <- server.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	select {
	case sig := <-stop:
		logger.Info("shutting down", "signal", sig.String())
	case err := <-errs:
		if err != nil && err != http.ErrServerClosed {
			exit("serve", err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		logger.Error("shutdown", "error", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func exit(message string, err error) {
	slog.Error(message, "error", err)
	os.Exit(1)
}
