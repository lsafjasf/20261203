// Package server exposes the redaction pipeline over HTTP.
package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"

	"redactd/internal/mock"
	"redactd/internal/store"
)

// Server wires the store, policies and mock tools to HTTP handlers.
type Server struct {
	st     *store.Store
	webDir string
	mux    *http.ServeMux
}

func New(st *store.Store, webDir string) *Server {
	s := &Server{st: st, webDir: webDir, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /", s.handleIndex)
	s.mux.HandleFunc("GET /app.js", s.handleAppJS)
	s.mux.HandleFunc("GET /api/tools", s.handleTools)
	s.mux.HandleFunc("GET /api/policies", s.handlePolicies)
	s.mux.HandleFunc("POST /api/calls", s.handleCreateCall)
	s.mux.HandleFunc("GET /api/calls", s.handleCalls)
	s.mux.HandleFunc("GET /api/audit", s.handleAudit)
	s.mux.HandleFunc("POST /api/recover", s.handleRecover)
	s.mux.HandleFunc("GET /api/access-log", s.handleAccessLog)
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func newID(prefix string) string {
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	return prefix + "_" + hex.EncodeToString(buf)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, s.webDir+"/index.html")
}

func (s *Server) handleAppJS(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, s.webDir+"/app.js")
}

func (s *Server) handleTools(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"tools": mock.Tools(), "source": "local mock"})
}

func (s *Server) handlePolicies(w http.ResponseWriter, r *http.Request) {
	policies, err := s.st.Policies()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"policies": policies})
}
