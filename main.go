package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
)

//go:embed static
var staticFS embed.FS

func main() {
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	store, err := NewStore(dataDir)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}
	static, err := fs.Sub(staticFS, "static")
	if err != nil {
		log.Fatalf("加载静态资源失败: %v", err)
	}
	srv := NewServer(store, http.FileServer(http.FS(static)))
	log.Printf("CSV 字段元数据服务已启动: http://localhost%s (数据目录 %s)", addr, dataDir)
	log.Fatal(http.ListenAndServe(addr, srv))
}
