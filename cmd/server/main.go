package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"specdiff/internal/httpapi"
	"specdiff/internal/mockdata"
	"specdiff/internal/service"
	"specdiff/internal/store"
	"specdiff/web"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	mockPath := flag.String("mock", "mock/catalog.json", "local mock catalog path")
	dataDir := flag.String("data", "data", "JSON persistence directory")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	catalog, err := mockdata.Load(*mockPath)
	if err != nil {
		logger.Error("load local mock", "error", err)
		os.Exit(1)
	}
	persistence, err := store.New(*dataDir, catalog)
	if err != nil {
		logger.Error("open JSON store", "error", err)
		os.Exit(1)
	}
	app := service.New(persistence, catalog)
	handler := httpapi.New(app, http.FS(web.Content), logger)
	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()

	displayURL := *addr
	if strings.HasPrefix(displayURL, ":") {
		displayURL = "http://localhost" + displayURL
	} else {
		displayURL = "http://" + displayURL
	}
	logger.Info("specdiff ready", "url", displayURL, "mock", *mockPath, "data", *dataDir)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("serve", "error", err)
		os.Exit(1)
	}
}
