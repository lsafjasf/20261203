// Command campaignboard 启动营销活动任务看板服务：
// Go 1.24 标准库 HTTP 服务 + 嵌入的原生 HTML/JS 看板 + JSON 文件持久化。
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"campaignboard/internal/api"
	"campaignboard/internal/engine"
	"campaignboard/internal/mock"
	"campaignboard/internal/store"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("[campaignboard] ")

	dataDir := envOr("CAMPAIGN_DATA_DIR", "data")
	addr := ":" + envOr("PORT", "18080")

	files, err := store.Open(dataDir)
	if err != nil {
		log.Fatalf("初始化 JSON 存储失败: %v", err)
	}

	svc, err := engine.NewService(files, mock.NewGateway())
	if err != nil {
		log.Fatalf("加载持久化状态失败: %v", err)
	}
	if err := svc.SeedIfEmpty(); err != nil {
		log.Printf("警告: 演示数据种子写入失败: %v", err)
	}

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           api.New(svc).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("任务看板已启动: http://localhost%s （数据目录 %s）", addr, files.Dir)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serverErr:
		log.Fatalf("HTTP 服务失败: %v", err)
	case <-ctx.Done():
		log.Printf("收到退出信号，正在关闭服务...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("优雅关闭失败: %v", err)
		}
		log.Printf("已关闭，JSON 数据保留在 %s", files.Dir)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
