package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/lsafjasf/auditserver/internal/api"
	"github.com/lsafjasf/auditserver/internal/service"
	"github.com/lsafjasf/auditserver/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "JSON 状态文件目录")
	webDir := flag.String("web", "web", "前端静态文件目录")
	noSeed := flag.Bool("no-seed", false, "首次启动不写入演示数据")
	flag.Parse()

	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		log.Fatalf("创建数据目录失败: %v", err)
	}

	st := store.New(*dataDir)
	svc, err := service.New(st, !*noSeed)
	if err != nil {
		log.Fatalf("初始化服务失败: %v", err)
	}

	webRoot, err := filepath.Abs(*webDir)
	if err != nil {
		log.Fatalf("定位前端目录失败: %v", err)
	}

	// API 与静态站点挂在不同前缀，避免 ServeMux 模式注册冲突。
	rootMux := http.NewServeMux()
	rootMux.Handle("/api/", api.New(svc).Handler())
	rootMux.Handle("/", http.FileServer(http.Dir(webRoot)))

	log.Printf("活动报名审核服务已启动: http://localhost%s （数据目录: %s）", *addr, *dataDir)
	if err := http.ListenAndServe(*addr, rootMux); err != nil {
		log.Fatal(err)
	}
}
