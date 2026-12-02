package main

import (
	"encoding/json"
	"log"
	"net/http"
	"time"
)

type Server struct {
	store   *Store
	engine  *Engine
	mock    *MockConflictSource
	dataDir string
}

func NewServer(store *Store, dataDir string) *Server {
	return &Server{
		store:   store,
		engine:  NewEngine(),
		mock:    NewMockConflictSource(store.MockDataset()),
		dataDir: dataDir,
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.Handle("GET /static/", staticHandler())

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/session", s.handleSessionGet)
	mux.HandleFunc("POST /api/session", s.handleSessionSet)
	mux.HandleFunc("GET /api/priority", s.handlePriority)
	mux.HandleFunc("GET /api/rules", s.handleRules)
	mux.HandleFunc("GET /api/rules/{id}", s.handleRuleDetail)
	mux.HandleFunc("GET /api/conflict-samples", s.handleSamples)
	mux.HandleFunc("GET /api/conflict-samples/{id}", s.handleSampleDetail)
	mux.HandleFunc("GET /api/chain/{id}", s.handleChain)
	mux.HandleFunc("POST /api/evaluate", s.handleEvaluate)
	mux.HandleFunc("GET /api/versions", s.handleVersions)
	mux.HandleFunc("GET /api/audit", s.handleAudit)

	mux.HandleFunc("POST /api/admin/rules", s.handleCreateRule)
	mux.HandleFunc("PUT /api/admin/rules/{id}", s.handleUpdateRule)
	mux.HandleFunc("DELETE /api/admin/rules/{id}", s.handleDeleteRule)
	mux.HandleFunc("POST /api/admin/rules/{id}/toggle", s.handleToggleRule)

	return requestLogger(mux)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	contents, err := indexHTML()
	if err != nil {
		http.Error(w, "index page unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(contents)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"engine_version": s.engine.Version,
		"go_directive":   "go 1.24",
		"data_dir":       s.dataDir,
		"rule_count":     len(s.store.Rules()),
		"sample_count":   len(s.mock.List()),
		"time":           time.Now().Format(time.RFC3339),
	})
}

func (s *Server) handlePriority(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"principle": "平台不可关闭底线 > 内容安全核心限制 > 工作流权限 > 系统 Prompt > 租户规则；硬限制拥有绝对否决权。",
		"layers":    LayerOrder,
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

type apiErrorBody struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func writeAPIError(w http.ResponseWriter, status int, code, message string, details ...any) {
	var detail any
	if len(details) > 0 {
		detail = details[0]
	}
	writeJSON(w, status, apiErrorBody{Error: apiError{Code: code, Message: message, Details: detail}})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		return err
	}
	return nil
}

func isAdminRequest(r *http.Request) bool {
	if cookie, err := r.Cookie("rule_console_role"); err == nil && cookie.Value == "admin" {
		return true
	}
	if r.Header.Get("X-Admin-Role") == "admin" || r.Header.Get("X-Admin") == "true" {
		return true
	}
	return r.URL.Query().Get("as") == "admin"
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.RequestURI(), time.Since(start).Round(time.Millisecond))
	})
}
