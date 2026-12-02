package handoff

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// Server exposes the handoff validation API, the local mocks, and the
// native HTML/JS panel.
type Server struct {
	store *Store
	mux   *http.ServeMux
}

func NewServer(store *Store, webDir string) *Server {
	s := &Server{store: store, mux: http.NewServeMux()}
	s.mux.HandleFunc("POST /api/handoffs", s.createHandoff)
	s.mux.HandleFunc("GET /api/handoffs", s.listHandoffs)
	s.mux.HandleFunc("GET /api/handoffs/{id}", s.getHandoff)
	s.mux.HandleFunc("POST /api/handoffs/{id}/lease", s.acquireLease)
	s.mux.HandleFunc("DELETE /api/handoffs/{id}/lease", s.releaseLease)
	s.mux.HandleFunc("POST /api/handoffs/{id}/checkpoint", s.saveCheckpoint)
	s.mux.HandleFunc("POST /api/handoffs/{id}/permissions", s.savePermissions)
	s.mux.HandleFunc("POST /api/handoffs/{id}/reviews", s.appendReview)
	s.mux.HandleFunc("GET /api/handoffs/{id}/reviews", s.getReviews)
	s.mux.HandleFunc("POST /api/execute", s.execute)
	s.mux.HandleFunc("POST /mock/planner", MockPlanner)
	s.mux.HandleFunc("POST /mock/reviewer", MockReviewer)
	s.mux.Handle("GET /", http.FileServer(http.Dir(webDir)))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrLeaseHeld):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrLeaseInvalid), errors.Is(err, ErrPlanHash):
		writeError(w, http.StatusForbidden, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *Server) createHandoff(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Goal        string   `json:"goal"`
		Constraints []string `json:"constraints"`
		Evidence    []string `json:"evidence"`
		Pending     []string `json:"pending"`
		PlanHash    string   `json:"planHash"`
		Owner       string   `json:"owner"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Goal == "" || req.Owner == "" {
		writeError(w, http.StatusBadRequest, "goal and owner are required")
		return
	}
	writeJSONResponse(w, http.StatusCreated, s.store.Create(
		req.Goal, req.Constraints, req.Evidence, req.Pending, req.PlanHash, req.Owner))
}

func (s *Server) listHandoffs(w http.ResponseWriter, _ *http.Request) {
	writeJSONResponse(w, http.StatusOK, s.store.List())
}

func (s *Server) getHandoff(w http.ResponseWriter, r *http.Request) {
	h, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, h)
}

func (s *Server) acquireLease(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Holder     string `json:"holder"`
		TTLSeconds int    `json:"ttlSeconds"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Holder == "" {
		writeError(w, http.StatusBadRequest, "holder is required")
		return
	}
	ttl := time.Duration(req.TTLSeconds) * time.Second
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	lease, err := s.store.AcquireLease(r.PathValue("id"), req.Holder, ttl)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, lease)
}

func (s *Server) releaseLease(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := s.store.ReleaseLease(r.PathValue("id"), req.Token); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
