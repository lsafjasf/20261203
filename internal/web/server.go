package web

import (
	"embed"
	"encoding/json"
	"net/http"

	"capacityq/internal/mock"
	"capacityq/internal/scheduler"
)

//go:embed static/*
var staticFS embed.FS

type Server struct {
	sch *scheduler.Scheduler
	gen *mock.Generator
	mux *http.ServeMux
}

func NewServer(sch *scheduler.Scheduler, gen *mock.Generator) *Server {
	s := &Server{
		sch: sch,
		gen: gen,
		mux: http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/capacity", s.handleCapacity)
	s.mux.HandleFunc("GET /api/jobs", s.handleJobs)
	s.mux.HandleFunc("POST /api/jobs", s.handleSubmit)
	s.mux.HandleFunc("GET /api/jobs/{id}", s.handleGetJob)
	s.mux.HandleFunc("POST /api/jobs/{id}/cancel", s.handleCancel)
	s.mux.HandleFunc("GET /api/starvations", s.handleStarvations)
	s.mux.HandleFunc("GET /api/tenants", s.handleTenants)
	s.mux.HandleFunc("POST /api/mock/start", s.handleMockStart)
	s.mux.HandleFunc("POST /api/mock/stop", s.handleMockStop)
	s.mux.HandleFunc("POST /api/mock/burst", s.handleMockBurst)
	s.mux.HandleFunc("GET /api/health", s.handleHealth)

	sub := http.FileServerFS(staticFS)
	s.mux.Handle("GET /", sub)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
