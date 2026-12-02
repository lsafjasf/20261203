package main

import (
	"flag"
	"log"
	"net/http"

	"metricqa/internal/server"
	"metricqa/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	historyDir := flag.String("history", "data/history", "历史问答 JSON 目录")
	webDir := flag.String("web", "web", "原生 HTML/JS 静态资源目录")
	flag.Parse()

	st := store.New(*historyDir, store.SeedData{})
	srv := server.New(st, *webDir)

	log.Printf("指标问答服务监听 %s（历史目录 %s）", *addr, *historyDir)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
