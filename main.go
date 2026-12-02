package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("addr", envOr("EXCEPTION_ADDR", ":8080"), "HTTP listen address")
	dataDir := flag.String("data", envOr("EXCEPTION_DATA_DIR", "data"), "JSON data directory (policy references & review conditions)")
	flag.Parse()

	server, err := NewServer(*dataDir)
	if err != nil {
		log.Fatalf("初始化失败: %v", err)
	}
	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("例外合规工作台已启动: http://localhost%s", displayAddr(*addr))
		abs, _ := filepath.Abs(*dataDir)
		log.Printf("JSON 配置目录: %s", abs)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP 服务异常: %v", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	log.Println("收到退出信号，正在关闭服务 ...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("优雅关闭失败: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func displayAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return addr
	}
	return ":" + addr
}
