// Package api exposes the table-merge workflow over net/http using only
// the Go standard library.
package api

import (
	"encoding/json"
	"net/http"

	"tablemerge/internal/join"
	"tablemerge/internal/model"
	"tablemerge/internal/store"
)

type Server struct {
	store *store.Store
	mux   *http.ServeMux
}

func New(st *store.Store) *Server {
	s := &Server{store: st, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/tables", s.handleTables)
	s.mux.HandleFunc("POST /api/suggestions", s.handleSuggestions)
	s.mux.HandleFunc("POST /api/configs", s.handleCreateConfig)
	s.mux.HandleFunc("GET /api/configs", s.handleListConfigs)
	s.mux.HandleFunc("GET /api/configs/{id}", s.handleGetConfig)
	s.mux.HandleFunc("PUT /api/configs/{id}", s.handleUpdateConfig)
	s.mux.HandleFunc("GET /api/configs/{id}/preview", s.handlePreview)
	s.mux.HandleFunc("POST /api/configs/{id}/lock", s.handleLock)
	s.mux.HandleFunc("POST /api/configs/{id}/merge", s.handleMerge)
	s.mux.HandleFunc("GET /api/merged", s.handleMerged)
	s.mux.HandleFunc("POST /api/rollback", s.handleRollback)
	s.mux.HandleFunc("POST /api/dev/drift/{table}", s.handleDrift)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func (s *Server) handleTables(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]*model.Table{
		"left": s.store.Left(), "right": s.store.Right(),
	})
}

type suggestReq struct {
	LeftKeys  []string `json:"leftKeys"`
	RightKeys []string `json:"rightKeys"`
}

func (s *Server) handleSuggestions(w http.ResponseWriter, r *http.Request) {
	var req suggestReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	left, right := s.store.Left(), s.store.Right()
	if err := validateKeys(left, right, req.LeftKeys, req.RightKeys); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	sug := join.Analyze(left, right, req.LeftKeys, req.RightKeys)
	writeJSON(w, http.StatusOK, sug)
}

func validateKeys(left, right *model.Table, lk, rk []string) error {
	if len(lk) == 0 || len(rk) == 0 {
		return errStr("both join keys must contain at least one column")
	}
	if len(lk) != len(rk) {
		return errStr("composite key column counts must match")
	}
	for _, c := range lk {
		if !left.HasColumn(c) {
			return errStr("left table has no column " + c)
		}
	}
	for _, c := range rk {
		if !right.HasColumn(c) {
			return errStr("right table has no column " + c)
		}
	}
	return nil
}

type errStr string

func (e errStr) Error() string { return string(e) }
