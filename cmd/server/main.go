// Command server 启动采购申请审批服务：Go 1.24 标准库 net/http，
// 数据持久化到 DATA_DIR（默认 ./data）下的 JSON 文件。
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"prapproval/internal/service"
	"prapproval/internal/store"
	"prapproval/internal/web"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", ":18080"), "HTTP 监听地址，也可用 ADDR 环境变量")
	dataDir := flag.String("data", envOr("DATA_DIR", "data"), "JSON 数据目录，也可用 DATA_DIR 环境变量")
	flag.Parse()

	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("[prapproval] ")

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("打开 JSON 数据目录失败: %v", err)
	}
	svc := service.New(st)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           web.New(svc),
		ReadHeaderTimeout: 10 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		host := *addr
		if strings.HasPrefix(host, ":") {
			host = "localhost" + host
		}
		log.Printf("服务已启动：http://%s/ （数据目录：%s）", host, st.Dir())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-serverErr:
		if err != nil {
			log.Fatalf("HTTP 服务启动失败: %v", err)
		}
	case sig := <-stop:
		log.Printf("收到信号 %s，开始优雅关闭", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("优雅关闭出错: %v", err)
		}
	}
	log.Println("服务已停止")
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
