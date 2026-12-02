package main

import (
	"flag"
	"log"
	"net/http"

	"evalset/internal/httpapi"
	"evalset/internal/service"
	"evalset/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "JSON 数据目录")
	flag.Parse()

	db, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("打开数据目录失败: %v", err)
	}
	svc := service.New(db)
	if err := svc.SeedIfEmpty(); err != nil {
		log.Fatalf("初始化种子数据失败: %v", err)
	}

	log.Printf("评测集服务已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, httpapi.New(svc)); err != nil {
		log.Fatalf("HTTP 服务退出: %v", err)
	}
}
