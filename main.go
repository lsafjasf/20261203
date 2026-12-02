package main

import (
	"log"
	"net/http"
	"os"
	"time"
)

func seedEntries() []*Entry {
	now := time.Now().UTC()
	return []*Entry{
		{ID: "TASK-101", Title: "支持深色模式切换", Kind: KindAdded, Status: StatusUnreleased, UpdatedAt: now},
		{ID: "TASK-102", Title: "导出 CSV 报表", Kind: KindAdded, Status: StatusUnreleased, UpdatedAt: now},
		{ID: "TASK-103", Title: "默认分页大小从 20 调整为 50", Kind: KindChanged, Status: StatusUnreleased, UpdatedAt: now},
		{ID: "TASK-104", Title: "登录接口超时时间调优", Kind: KindChanged, Status: StatusUnreleased, UpdatedAt: now},
		{ID: "TASK-105", Title: "列表页筛选条件丢失", Kind: KindFixed, Status: StatusUnreleased, UpdatedAt: now},
		{ID: "TASK-106", Title: "移动端导航栏遮挡内容", Kind: KindFixed, Status: StatusUnreleased, UpdatedAt: now},
	}
}

func main() {
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	store := NewStore(dataDir)
	if entries, err := store.LoadEntries(); err != nil {
		log.Fatalf("load entries: %v", err)
	} else if len(entries) == 0 {
		if err := store.SaveEntries(seedEntries()); err != nil {
			log.Fatalf("seed entries: %v", err)
		}
		log.Printf("seeded sample entries into %s", dataDir)
	}

	srv := &Server{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", srv.handleState)
	mux.HandleFunc("POST /api/generate", srv.handleGenerate)
	mux.HandleFunc("POST /api/publish", srv.handlePublish)
	mux.HandleFunc("POST /api/entries/{id}/withdraw", srv.handleWithdraw)
	mux.HandleFunc("POST /api/entries/{id}/rollback", srv.handleRollback)
	mux.HandleFunc("POST /api/entries/{id}/reopen", srv.handleReopen)
	mux.HandleFunc("PUT /api/notes/{id}", srv.handleUpdateNote)
	mux.HandleFunc("PUT /api/notes-order", srv.handleOrder)
	mux.HandleFunc("GET /api/versions/{id}", srv.handleGetVersion)
	mux.Handle("GET /", http.FileServer(http.Dir("static")))

	log.Printf("release notes server listening on %s (data: %s)", addr, dataDir)
	log.Fatal(http.ListenAndServe(addr, mux))
}
