package main

import (
	"flag"
	"log"
	"net/http"

	"apidiff/internal/registry"
	"apidiff/internal/scan"
	"apidiff/internal/server"
	"apidiff/mock"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataPath := flag.String("data", "data/registry.json", "JSON 登记文件路径")
	flag.Parse()

	interfaces, err := mock.Load()
	if err != nil {
		log.Fatalf("加载本地 mock 失败: %v", err)
	}

	store := registry.NewStore(*dataPath)
	// 启动时先跑一次扫描，保证登记与当前 mock 差异一致；人工判断不会被重置。
	if _, err := scan.Run(interfaces, store); err != nil {
		log.Fatalf("初始扫描失败: %v", err)
	}

	srv := server.New(store, interfaces)
	log.Printf("apidiff 服务已启动: http://localhost%s（登记文件 %s）", *addr, *dataPath)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
