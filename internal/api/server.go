// Package api exposes the review store over a small JSON HTTP API and serves
// the static native HTML/JavaScript review page. It depends only on the
// standard library.
package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"codereview/internal/models"
	"codereview/internal/scanner"
	"codereview/internal/store"
	"codereview/internal/suggest"
)

// Server wires store, scanner and mock metadata into HTTP handlers.
type Server struct {
	Store   *store.Store
	Scanner *scanner.Scanner
	WebDir  string
	mux     *http.ServeMux
}

// New constructs the router. scan may be nil if scanning is disabled.
func New(st *store.Store, sc *scanner.Scanner, webDir string) *Server {
	s := &Server{Store: st, Scanner: sc, WebDir: webDir, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/findings", s.listFindings)
	s.mux.HandleFunc("GET /api/findings/{id}", s.getFinding)
	s.mux.HandleFunc("PUT /api/findings/{id}/category", s.updateCategory)
	s.mux.HandleFunc("PUT /api/findings/{id}/severity", s.updateSeverity)
	s.mux.HandleFunc("PUT /api/findings/{id}/severity-lock", s.toggleLock)
	s.mux.HandleFunc("PUT /api/findings/{id}/resolve", s.setResolve)
	s.mux.HandleFunc("PUT /api/findings/{id}/comment", s.updateComment)
	s.mux.HandleFunc("PUT /api/findings/{id}/conflict/resolve", s.resolveConflict)
	s.mux.HandleFunc("POST /api/scans", s.runScan)
	s.mux.HandleFunc("GET /api/meta", s.meta)
	s.mux.HandleFunc("GET /api/state", s.getState)

	if s.WebDir != "" {
		s.mux.Handle("GET /", http.FileServer(http.Dir(s.WebDir)))
	}
}

// Handler returns the wrapped router with simple request logging.
func (s *Server) Handler() http.Handler {
	return logging(s.mux)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		log.Printf("%s %s", r.Method, r.URL.Path)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) listFindings(w http.ResponseWriter, r *http.Request) {
	findings, state := s.Store.Snapshot()
	statusFilter := r.URL.Query().Get("status")
	fileFilter := r.URL.Query().Get("file")
	conflictsOnly := r.URL.Query().Has("conflicts")

	out := make([]*models.Finding, 0, len(findings))
	for _, f := range findings {
		if statusFilter != "" && f.Status != statusFilter {
			continue
		}
		if fileFilter != "" && f.File != fileFilter {
			continue
		}
		if conflictsOnly && (f.Conflict == nil || !f.Conflict.Open) {
			continue
		}
		out = append(out, f)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"findings": out,
		"state":    state,
		"count":    len(out),
	})
}

func (s *Server) getFinding(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	findings, _ := s.Store.Snapshot()
	for _, f := range findings {
		if f.ID == id {
			writeJSON(w, http.StatusOK, f)
			return
		}
	}
	writeError(w, http.StatusNotFound, "finding not found")
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"categories": suggest.Categories,
		"severities": suggest.Severities,
		"engine":     "local-mock-rules",
	})
}

func (s *Server) getState(w http.ResponseWriter, r *http.Request) {
	_, state := s.Store.Snapshot()
	writeJSON(w, http.StatusOK, state)
}

func decodeEdit(r *http.Request) (store.EditRequest, error) {
	defer r.Body.Close()
	var req store.EditRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return req, err
	}
	req.Author = strings.TrimSpace(req.Author)
	if req.Author == "" {
		req.Author = "anonymous"
	}
	return req, nil
}

func mapStoreError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, store.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "code": "conflict"})
	case errors.Is(err, store.ErrSeverityLocked):
		writeJSON(w, http.StatusLocked, map[string]string{"error": err.Error(), "code": "severity_locked"})
	default:
		return false
	}
	return true
}
