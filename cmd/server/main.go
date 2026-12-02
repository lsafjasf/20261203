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

	"capacityq/internal/budget"
	"capacityq/internal/mock"
	"capacityq/internal/model"
	"capacityq/internal/scheduler"
	"capacityq/internal/store"
	"capacityq/internal/web"
)

func defaultPlans() map[string]model.Plan {
	return map[string]model.Plan{
		"basic":    {Name: "basic", MaxConcurrent: 2, Weight: 1},
		"standard": {Name: "standard", MaxConcurrent: 4, Weight: 3},
		"premium":  {Name: "premium", MaxConcurrent: 6, Weight: 6},
	}
}

func defaultTenants() []model.Tenant {
	return []model.Tenant{
		{ID: "tenant-basic", Name: "基础套餐租户", Plan: "basic", Active: true},
		{ID: "tenant-standard", Name: "标准套餐租户", Plan: "standard", Active: true},
		{ID: "tenant-premium", Name: "高级套餐租户", Plan: "premium", Active: true},
	}
}

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "./data", "directory for JSON state files")
	globalCapacity := flag.Int("capacity", 8, "hard global concurrency budget")
	starvationSec := flag.Int("starvation-after", 30, "seconds before a queued job is flagged as starving")
	flag.Parse()

	cfg := scheduler.DefaultConfig()
	cfg.GlobalCapacity = *globalCapacity
	cfg.StarvationAfter = time.Duration(*starvationSec) * time.Second

	st, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	budgets := budget.NewManager(cfg.GlobalCapacity, defaultPlans(), defaultTenants())
	sch := scheduler.New(cfg, budgets, st)
	if err := sch.Start(); err != nil {
		log.Fatalf("start scheduler: %v", err)
	}

	gen := mock.New(mock.DefaultConfig(), sch, budgets)
	server := &http.Server{
		Addr:              *addr,
		Handler:           web.NewServer(sch, gen).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("capacity queue listening on %s (global budget=%d, state=%s)", *addr, cfg.GlobalCapacity, st.Path())
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	log.Println("shutting down…")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("http shutdown: %v", err)
	}
	gen.Stop()
	if err := sch.Stop(); err != nil {
		log.Printf("persist final state: %v", err)
	}
	log.Println("stopped")
}
