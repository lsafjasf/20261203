// Package web exposes the appeal workflow over HTTP using only the Go 1.24
// standard library. All data endpoints speak JSON; the appeal page is native
// HTML/CSS/JavaScript served from an embedded or on-disk filesystem.
package web

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"runtime"
	"strings"

	"appealguard/internal/domain"
	"appealguard/internal/service"
)

// Server wires the service to an http.ServeMux.
type Server struct {
	svc    *service.Service
	mux    *http.ServeMux
	static fs.FS
}

// New creates the HTTP handler. static is the filesystem containing
// index.html, app.js and styles.css (typically an fs.Sub of an embed.FS).
func New(svc *service.Service, static fs.FS) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux(), static: static}
	s.routes()
	return s
}

// Handler returns the root http.Handler.
func (s *Server) Handler() http.Handler {
	return logRequests(s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.health)
	s.mux.HandleFunc("GET /api/mock/catalog", s.mockCatalog)
	s.mux.HandleFunc("POST /api/moderation/scan", s.scan)

	s.mux.HandleFunc("GET /api/rules", s.rules)
	s.mux.HandleFunc("POST /api/rules/rollback", s.rollback)

	s.mux.HandleFunc("GET /api/outputs", s.listOutputs)
	s.mux.HandleFunc("POST /api/outputs", s.createOutput)
	s.mux.HandleFunc("GET /api/outputs/{id}", s.getOutput)

	s.mux.HandleFunc("GET /api/appeals", s.listAppeals)
	s.mux.HandleFunc("POST /api/appeals", s.createAppeal)
	s.mux.HandleFunc("GET /api/appeals/{id}", s.getAppeal)
	s.mux.HandleFunc("POST /api/appeals/{id}/decide", s.decide)

	s.mux.HandleFunc("GET /api/audit", s.audit)
	s.mux.HandleFunc("POST /api/control/reset", s.reset)

	if s.static != nil {
		fileServer := http.FileServer(http.FS(s.static))
		s.mux.Handle("GET /", fileServer)
	}
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"service":   "appealguard",
		"goVersion": runtime.Version(),
		"time":      nowUTC(),
	})
}

func (s *Server) mockCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"detector":   domain.DetectorLocalMock,
		"categories": s.svc.Catalog(),
		"note":       "分类与可改片段均由本地 mock 提供，无网络调用。",
	})
}

func (s *Server) scan(w http.ResponseWriter, r *http.Request) {
	var req service.ScanRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	hits, version, err := s.svc.Scan(req)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ruleVersion":       version,
		"detector":          domain.DetectorLocalMock,
		"hits":              hits,
		"editableFragments": hits,
	})
}

func (s *Server) rules(w http.ResponseWriter, r *http.Request) {
	view, err := s.svc.RulesView()
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) rollback(w http.ResponseWriter, r *http.Request) {
	var req service.RollbackRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Actor == "" {
		req.Actor = actorFrom(r)
	}
	view, err := s.svc.RollbackRules(req)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) listOutputs(w http.ResponseWriter, r *http.Request) {
	out, err := s.svc.ListOutputs()
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createOutput(w http.ResponseWriter, r *http.Request) {
	var req service.CreateOutputRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out, err := s.svc.CreateOutput(req)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) getOutput(w http.ResponseWriter, r *http.Request) {
	out, err := s.svc.GetOutput(r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listAppeals(w http.ResponseWriter, r *http.Request) {
	out, err := s.svc.ListAppeals()
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createAppeal(w http.ResponseWriter, r *http.Request) {
	var req service.CreateAppealRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Appellant == "" {
		req.Appellant = actorFrom(r)
	}
	appeal, err := s.svc.CreateAppeal(req)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, appeal)
}

func (s *Server) getAppeal(w http.ResponseWriter, r *http.Request) {
	appeal, err := s.svc.GetAppeal(r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, appeal)
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	var req service.DecisionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Reviewer == "" {
		req.Reviewer = actorFrom(r)
	}
	appeal, record, err := s.svc.Decide(r.PathValue("id"), req)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"appeal": appeal, "decision": record})
}

func (s *Server) audit(w http.ResponseWriter, r *http.Request) {
	limit := 200
	if q := r.URL.Query().Get("limit"); q != "" {
		if n, err := parsePositive(q); err == nil {
			limit = n
		}
	}
	entries, err := s.svc.Audit(limit)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

func (s *Server) reset(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Reset(); err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset-ok"})
}

func (s *Server) writeServiceError(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	codeStr := "internal"
	switch {
	case errors.Is(err, domain.ErrNotFound):
		code, codeStr = http.StatusNotFound, "not_found"
	case errors.Is(err, domain.ErrVersionStale):
		code, codeStr = http.StatusConflict, "version_conflict"
	case errors.Is(err, domain.ErrConflict):
		code, codeStr = http.StatusConflict, "conflict"
	case errors.Is(err, domain.ErrBadRequest):
		code, codeStr = http.StatusBadRequest, "bad_request"
	}
	writeJSON(w, code, map[string]any{"error": err.Error(), "code": codeStr})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error(), "code": "invalid_json"})
}

func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		return err
	}
	// Reject trailing JSON values / extra documents.
	if dec.More() {
		return errors.New("multiple JSON values in request body")
	}
	return nil
}

func actorFrom(r *http.Request) string {
	if a := strings.TrimSpace(r.Header.Get("X-Actor")); a != "" {
		return a
	}
	return "reviewer"
}

func logRequests(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		h.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s -> %d", r.Method, r.URL.Path, sw.status)
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
