package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"
)

type server struct {
	store  *Store
	worker *Worker
}

func main() {
	store, err := OpenStore("data")
	if err != nil {
		log.Fatalf("打开数据目录失败: %v", err)
	}
	worker := NewWorker(store)
	// 崩溃恢复：回收残留租约，重放计费留档，从最后检查点继续
	if err := worker.Recover(); err != nil {
		log.Fatalf("崩溃恢复失败: %v", err)
	}
	go worker.Run()

	s := &server{store: store, worker: worker}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/tasks", s.createTask)
	mux.HandleFunc("GET /api/tasks", s.listTasks)
	mux.HandleFunc("GET /api/tasks/{id}", s.getTask)
	mux.HandleFunc("POST /api/tasks/{id}/cancel", s.cancelTask)
	mux.HandleFunc("POST /api/tasks/{id}/retry", s.retryTask)
	mux.HandleFunc("GET /api/billing", s.listBilling)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	log.Println("长上下文批处理队列服务已启动: http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}

type createReq struct {
	Name     string `json:"name"`
	Shards   int    `json:"shards"`
	FailRate int    `json:"fail_rate"`
}

func (s *server) createTask(w http.ResponseWriter, r *http.Request) {
	var req createReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "请求体不是合法 JSON", http.StatusBadRequest)
		return
	}
	if req.Shards < 1 || req.Shards > 200 {
		http.Error(w, "分片数需在 1-200 之间", http.StatusBadRequest)
		return
	}
	if req.FailRate < 0 || req.FailRate > 100 {
		http.Error(w, "失败率需在 0-100 之间", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		req.Name = "未命名任务"
	}
	buf := make([]byte, 4)
	_, _ = rand.Read(buf)
	t := &Task{
		ID:          "t-" + hex.EncodeToString(buf),
		Name:        req.Name,
		TotalShards: req.Shards,
		FailRate:    req.FailRate,
		Status:      StatusQueued,
		CreatedAt:   time.Now(),
	}
	for i := 0; i < req.Shards; i++ {
		t.Shards = append(t.Shards, &Shard{Index: i, Status: ShardPending})
	}
	if err := s.store.AddTask(t); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *server) listTasks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.ListTasks())
}

func (s *server) getTask(w http.ResponseWriter, r *http.Request) {
	t, ok := s.store.GetTask(r.PathValue("id"))
	if !ok {
		http.Error(w, "任务不存在", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *server) listBilling(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Billing())
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
