package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	store, err := OpenStore(dataDir)
	if err != nil {
		log.Fatalf("打开数据目录失败: %v", err)
	}
	svc := NewService(store)
	srv := &http.Server{
		Addr:    addr,
		Handler: (&api{svc: svc}).routes(),
	}
	log.Printf("查询评审服务已启动: http://localhost%s （数据目录 %s）", addr, dataDir)
	log.Fatal(srv.ListenAndServe())
}
