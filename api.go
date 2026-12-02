package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
)

type Server struct {
	engine *Engine
	store  *Store
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

type submitRequest struct {
	Tool           string `json:"tool"`
	Payload        string `json:"payload"`
	IdempotencyKey string `json:"idempotency_key"`
	MockOutcome    string `json:"mock_outcome"`
}

func (s *Server) handleSubmit(w http.ResponseWriter, r *http.Request) {
	var req submitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.Tool == "" {
		writeErr(w, http.StatusBadRequest, errors.New("tool 不能为空"))
		return
	}
	chain, created, err := s.engine.Submit(req.Tool, req.Payload, req.IdempotencyKey, req.MockOutcome)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	code := http.StatusOK
	if created {
		code = http.StatusCreated
	}
	writeJSON(w, code, map[string]any{"chain": chain, "created": created})
}

func (s *Server) handleListChains(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	chains := s.store.ListChains(status)
	sort.Slice(chains, func(i, j int) bool { return chains[i].CreatedAt.After(chains[j].CreatedAt) })
	writeJSON(w, http.StatusOK, map[string]any{"chains": chains})
}

func (s *Server) handleGetChain(w http.ResponseWriter, r *http.Request) {
	chain, ok := s.store.GetChain(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, ErrChainNotFound)
		return
	}
	writeJSON(w, http.StatusOK, chain)
}

func (s *Server) handleReconcile(w http.ResponseWriter, r *http.Request) {
	chain, err := s.engine.Reconcile(r.PathValue("id"))
	if errors.Is(err, ErrChainNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, chain)
}

func (s *Server) handleEnd(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	chain, err := s.engine.End(r.PathValue("id"), body.Reason)
	if errors.Is(err, ErrChainNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if errors.Is(err, ErrChainTerminal) {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, chain)
}

func (s *Server) handleRecords(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"unknowns":      s.store.Unknowns,
		"compensations": s.store.Compensations,
	})
}

func (s *Server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/calls", s.handleSubmit)
	mux.HandleFunc("GET /api/chains", s.handleListChains)
	mux.HandleFunc("GET /api/chains/{id}", s.handleGetChain)
	mux.HandleFunc("POST /api/chains/{id}/reconcile", s.handleReconcile)
	mux.HandleFunc("POST /api/chains/{id}/end", s.handleEnd)
	mux.HandleFunc("GET /api/records", s.handleRecords)
	mux.Handle("/", http.FileServer(http.Dir("static")))
	return mux
}
