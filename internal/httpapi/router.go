// Package httpapi exposes the branch service over net/http using only the
// Go 1.24 standard library: ServeMux routing, encoding/json and embed assets.
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"branchd/internal/service"
	"branchd/internal/store"
)

// Server wires the service to HTTP handlers.
type Server struct {
	service *service.Service
	mux     *http.ServeMux
}

// NewServer constructs the routed HTTP server.
func NewServer(svc *service.Service, webDir string) *Server {
	s := &Server{service: svc, mux: http.NewServeMux()}
	s.routes(webDir)
	return s
}

// Handler exposes the root mux.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes(webDir string) {
	mux := s.mux
	mux.HandleFunc("GET /api/health", s.health)

	mux.HandleFunc("GET /api/sessions", s.listSessions)
	mux.HandleFunc("POST /api/sessions", s.createSession)
	mux.HandleFunc("GET /api/sessions/{id}", s.getSession)
	mux.HandleFunc("POST /api/sessions/{id}/config", s.updateConfig)
	mux.HandleFunc("GET /api/sessions/{id}/graph", s.sessionGraph)
	mux.HandleFunc("GET /api/sessions/{id}/export/{branchId}", s.exportBranch)

	mux.HandleFunc("GET /api/sessions/{id}/branches", s.listBranches)
	mux.HandleFunc("POST /api/sessions/{id}/branches", s.forkBranch)
	mux.HandleFunc("POST /api/sessions/{id}/switch/{branchId}", s.switchBranch)
	mux.HandleFunc("GET /api/sessions/{id}/branches/{branchId}/messages", s.branchMessages)

	mux.HandleFunc("POST /api/sessions/{id}/messages", s.sendMessage)
	mux.HandleFunc("GET /api/messages/{messageId}", s.messageDetail)
	mux.HandleFunc("GET /api/sessions/{id}/retrievals", s.listRetrievals)

	mux.HandleFunc("POST /api/sessions/{id}/merges", s.startMerge)
	mux.HandleFunc("GET /api/sessions/{id}/merges", s.listMerges)
	mux.HandleFunc("POST /api/merges/{mergeId}/complete", s.completeMerge)
	mux.HandleFunc("GET /api/merges/{mergeId}/conflicts", s.listConflicts)
	mux.HandleFunc("POST /api/conflicts/{conflictId}/resolve", s.resolveConflict)

	mux.HandleFunc("GET /api/compare", s.compareBranches)

	mux.Handle("GET /", http.FileServer(http.Dir(webDir)))
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	if err := enc.Encode(payload); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
}
