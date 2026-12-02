package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
)

//go:embed web/index.html web/app.js web/styles.css
var webFS embed.FS

type Server struct {
	service *Service
	mux     *http.ServeMux
}

func NewServer(service *Service) *Server {
	server := &Server{service: service, mux: http.NewServeMux()}
	server.routes()
	return server
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/sources", s.handleSources)
	s.mux.HandleFunc("POST /api/feedback", s.handleIngest)
	s.mux.HandleFunc("GET /api/candidates", s.handleListCandidates)
	s.mux.HandleFunc("GET /api/candidates/{id}", s.handleCandidateDetail)
	s.mux.HandleFunc("POST /api/candidates/{id}/review", s.handleReview)
	s.mux.HandleFunc("POST /api/candidates/{id}/withdraw", s.handleWithdraw)
	s.mux.HandleFunc("POST /api/candidates/{id}/mock-run", s.handleMockRun)
	s.mux.HandleFunc("GET /api/withdrawals", s.handleListWithdrawals)
	s.mux.HandleFunc("GET /api/source-distribution", s.handleDistribution)
	s.mux.HandleFunc("GET /api/snapshot", s.handleSnapshot)
	s.mux.HandleFunc("POST /api/mock/respond", s.handleMockRespond)
	s.mux.HandleFunc("POST /api/regression/run", s.handleRunAllRegression)

	webRoot, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("web assets unavailable: %v", err)
	}
	s.mux.Handle("GET /", http.FileServer(http.FS(webRoot)))
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":          "ok",
		"service":         "feedback-eval",
		"privacy_version": PrivacyVersion,
		"snapshot_schema": SnapshotSchema,
		"mock_responder":  MockResponder,
		"stdlib_only":     true,
	})
}

func (s *Server) handleSources(w http.ResponseWriter, r *http.Request) {
	type sourceView struct {
		Name  string `json:"name"`
		Label string `json:"label"`
	}
	items := make([]sourceView, 0, len(allowedSources))
	for name, label := range allowedSources {
		items = append(items, sourceView{Name: name, Label: label})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	if err := decoder.Decode(destination); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_json", "message": err.Error()})
		return false
	}
	return true
}

func writeServiceError(w http.ResponseWriter, err error) {
	var validation *ValidationError
	if errors.As(err, &validation) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":  "validation_failed",
			"issues": validation.Issues,
		})
		return
	}
	var conflict *ConflictError
	if errors.As(err, &conflict) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "conflict", "message": conflict.Message})
		return
	}
	if errors.Is(err, ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found", "message": "resource not found"})
		return
	}
	log.Printf("request failed: %v", err)
	writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal_error"})
}
