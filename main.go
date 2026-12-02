package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	store, err := NewStore("data")
	if err != nil {
		log.Fatalf("加载数据目录失败: %v", err)
	}
	if err := seed(store); err != nil {
		log.Fatalf("初始化种子数据失败: %v", err)
	}

	srv := &server{store: store}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/routes", srv.routes)
	mux.HandleFunc("POST /api/routes", srv.createRoute)
	mux.HandleFunc("GET /api/routes/{id}", srv.routeDetail)
	mux.HandleFunc("POST /api/routes/{id}/schema", srv.rebindSchema)
	mux.HandleFunc("POST /api/routes/{id}/examples", srv.createExample)
	mux.HandleFunc("POST /api/routes/{id}/validate", srv.validateRoute)
	mux.HandleFunc("POST /api/routes/{id}/generate", srv.generate)
	mux.HandleFunc("POST /api/routes/{id}/rollback", srv.rollback)
	mux.HandleFunc("GET /api/routes/{id}/snapshots", srv.snapshots)
	mux.HandleFunc("GET /api/schemas", srv.schemas)
	mux.HandleFunc("POST /api/schemas", srv.createSchema)
	mux.HandleFunc("GET /api/callers", srv.callers)
	mux.HandleFunc("POST /api/callers", srv.createCaller)
	mux.HandleFunc("PUT /api/overrides", srv.putOverride)
	mux.HandleFunc("GET /api/mock/hint", srv.mockHint)
	mux.HandleFunc("GET /api/impact", srv.impact)

	mux.Handle("GET /", http.FileServer(http.Dir("static")))

	addr := ":8080"
	if p := os.Getenv("PORT"); p != "" {
		addr = ":" + p
	}
	log.Printf("接口文档服务已启动: http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
