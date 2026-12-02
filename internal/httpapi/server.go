package httpapi

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strings"

	"incidentretro/internal/retro"
)

type Server struct {
	service *retro.Service
	assets  fs.FS
	logger  *log.Logger
}

func New(service *retro.Service, assets fs.FS, logger *log.Logger) http.Handler {
	server := &Server{service: service, assets: assets, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", server.health)
	mux.HandleFunc("GET /api/state", server.state)
	mux.HandleFunc("POST /api/evidence", server.addEvidence)
	mux.HandleFunc("POST /api/approvals", server.approve)
	mux.HandleFunc("POST /api/reopen", server.reopen)
	mux.HandleFunc("POST /api/edits", server.edits)
	mux.HandleFunc("POST /api/actions", server.addAction)
	mux.HandleFunc("POST /api/owners", server.assignOwner)
	mux.HandleFunc("POST /api/mock-summary", server.mockSummary)
	mux.HandleFunc("/api/", server.apiNotFound)
	mux.Handle("/", http.FileServer(http.FS(assets)))
	return server.security(server.logging(mux))
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) state(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.service.State())
}

func (s *Server) addEvidence(w http.ResponseWriter, r *http.Request) {
	var input retro.EvidenceInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, err)
		return
	}
	result, err := s.service.AddEvidence(input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) approve(w http.ResponseWriter, r *http.Request) {
	var input retro.ApprovalInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, err)
		return
	}
	state, err := s.service.Approve(input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"state": state})
}

func (s *Server) reopen(w http.ResponseWriter, r *http.Request) {
	var input retro.ReopenInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, err)
		return
	}
	state, err := s.service.Reopen(input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"state": state})
}

func (s *Server) edits(w http.ResponseWriter, r *http.Request) {
	var input retro.EditRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, err)
		return
	}
	result, err := s.service.ApplyEdits(input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) addAction(w http.ResponseWriter, r *http.Request) {
	var input retro.ActionInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, err)
		return
	}
	action, state, err := s.service.AddAction(input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"action": action, "state": state})
}

func (s *Server) assignOwner(w http.ResponseWriter, r *http.Request) {
	var input retro.OwnerInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, err)
		return
	}
	owner, state, err := s.service.AssignOwner(input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"owner": owner, "state": state})
}

func (s *Server) mockSummary(w http.ResponseWriter, _ *http.Request) {
	summary, state, err := s.service.GenerateMockSummary()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"summary": summary, "state": state})
}

func (s *Server) apiNotFound(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "API 路径不存在"})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return &retro.ValidationError{Message: "JSON 请求无效: " + err.Error()}
	}
	if decoder.More() {
		return &retro.ValidationError{Message: "JSON 请求只能包含一个对象"}
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	var conflict *retro.ConflictError
	var validation *retro.ValidationError
	var notFound *retro.NotFoundError
	switch {
	case errors.As(err, &conflict):
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": "检测到并发或来源版本冲突", "conflicts": conflict.Conflicts,
		})
	case errors.As(err, &validation):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": validation.Message})
	case errors.As(err, &notFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": notFound.Error()})
	default:
		log.Printf("request failed: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "服务内部错误"})
	}
}

func (s *Server) security(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; "+
				"connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.logger != nil && (strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/") {
			s.logger.Printf("%s %s", r.Method, r.URL.Path)
		}
		next.ServeHTTP(w, r)
	})
}
