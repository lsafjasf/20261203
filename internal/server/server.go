// Package server wires the confirmation store to a small HTTP API and serves
// a native HTML/JavaScript confirmation page (no frameworks, no CDN).
package server

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strings"

	"toolconfirm/internal/confirm"
)

//go:embed web
var webFS embed.FS

// Server holds HTTP dependencies.
type Server struct {
	store *confirm.Store
	mux   *http.ServeMux
}

type submitRequest struct {
	Tool   string         `json:"tool"`
	Params map[string]any `json:"params"`
}

type decisionRequest struct {
	PlanHash string `json:"planHash"`
}

type apiError struct {
	Error string `json:"error"`
}

// New builds the HTTP handler tree around the given store.
func New(store *confirm.Store) *Server {
	s := &Server{store: store, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("POST /api/actions", s.handleSubmit)
	s.mux.HandleFunc("GET /api/confirmations/{id}", s.handleGet)
	s.mux.HandleFunc("POST /api/confirmations/{id}/approve", s.handleApprove)
	s.mux.HandleFunc("POST /api/confirmations/{id}/reject", s.handleReject)
	s.mux.HandleFunc("POST /api/confirmations/{id}/execute", s.handleExecute)

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /", http.FileServer(http.FS(static)))
	s.mux.HandleFunc("GET /confirm/{id}", s.handleConfirmationPage)
}

// Handler exposes the registered routes.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) handleConfirmationPage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.store.Get(id); err != nil {
		http.Error(w, "confirmation not found", http.StatusNotFound)
		return
	}
	raw, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "page unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(raw)
}

func (s *Server) handleSubmit(w http.ResponseWriter, r *http.Request) {
	var req submitRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Tool) == "" {
		writeError(w, http.StatusBadRequest, "tool is required")
		return
	}
	confirmation, err := s.store.Submit(r.Context(), req.Tool, req.Params)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, confirmation)
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	confirmation, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, confirmation)
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	var req decisionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	confirmation, err := s.store.Approve(r.Context(), r.PathValue("id"), req.PlanHash)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, confirmation)
}

func (s *Server) handleReject(w http.ResponseWriter, r *http.Request) {
	var req decisionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	confirmation, err := s.store.Reject(r.Context(), r.PathValue("id"), req.PlanHash)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, confirmation)
}

func (s *Server) handleExecute(w http.ResponseWriter, r *http.Request) {
	confirmation, err := s.store.Execute(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, confirmation)
}

func decodeJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return errors.New("invalid JSON body: " + err.Error())
	}
	return nil
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, confirm.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, confirm.ErrHashMismatch):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, confirm.ErrExpired):
		writeError(w, http.StatusGone, err.Error())
	case errors.Is(err, confirm.ErrNotPending), errors.Is(err, confirm.ErrNotApproved):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, apiError{Error: message})
}
