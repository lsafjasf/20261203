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

	"refactorcheckpoint/internal/refactor"
)

//go:embed web
var webFiles embed.FS

func main() {
	dataDir := env("DATA_DIR", "data")
	addr := env("ADDR", ":8080")
	store, err := refactor.NewStore(dataDir)
	if err != nil {
		log.Fatal(err)
	}

	mock := refactor.LocalMock{Version: "2026.12"}
	planner := refactor.Planner{Analyzer: refactor.Analyzer{}, Mock: mock}
	graph := refactor.DemoGraph()
	if len(store.ListPlans()) == 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		plan, buildErr := planner.Build(ctx, "plan-billing-invoice", graph)
		cancel()
		if buildErr != nil {
			log.Fatal(buildErr)
		}
		if err := store.SavePlan(plan); err != nil {
			log.Fatal(err)
		}
		log.Printf("seeded plan %s in %s", plan.ID, dataDir)
	}

	updater := refactor.NewIncrementalUpdater(graph)
	executor := refactor.NewExecutor(store, mock, updater)
	static, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr:              addr,
		Handler:           refactor.NewServer(store, executor, updater, mock, static).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("refactor checkpoint service listening on %s", addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
