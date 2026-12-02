package main

import (
	"context"
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"defectreview/internal/httpapi"
	"defectreview/internal/service"
)

//go:embed web
var embeddedWeb embed.FS

func main() {
	defaultAddr := envOr("ADDR", "")
	if defaultAddr == "" {
		defaultAddr = ":" + envOr("PORT", "8080")
	}
	addr := flag.String("addr", defaultAddr, "HTTP listen address")
	dataDir := flag.String("data", envOr("DATA_DIR", "./data"), "JSON data directory")
	noSeed := flag.Bool("no-seed", false, "do not create demo reports on first start")
	flag.Parse()

	webFS, err := fs.Sub(embeddedWeb, "web")
	if err != nil {
		log.Fatalf("load embedded web assets: %v", err)
	}
	svc, err := service.New(*dataDir, !*noSeed)
	if err != nil {
		log.Fatalf("initialize service: %v", err)
	}
	handler := httpapi.New(svc, webFS)
	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Printf("defect review console listening on %s (data: %s)", displayURL(*addr), svc.DataDir())
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func displayURL(addr string) string {
	if addr == "" {
		return ""
	}
	if strings.Contains(addr, "://") {
		return addr
	}
	if addr[0] == ':' {
		return "http://localhost" + addr
	}
	return "http://" + addr
}
