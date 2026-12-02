package api

import (
	"encoding/json"
	"net/http"
	"sync"
)

// scanMu serializes full scan runs so concurrent triggers cannot interleave.
var scanMu sync.Mutex

func (s *Server) updateCategory(w http.ResponseWriter, r *http.Request) {
	req, err := decodeEdit(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	f, err := s.Store.UpdateCategory(r.PathValue("id"), req)
	if err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) updateSeverity(w http.ResponseWriter, r *http.Request) {
	req, err := decodeEdit(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	f, err := s.Store.UpdateSeverity(r.PathValue("id"), req)
	if err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, f)
}

type lockRequest struct {
	Author string `json:"author"`
	Locked bool   `json:"locked"`
}

func (s *Server) toggleLock(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var req lockRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Author == "" {
		req.Author = "anonymous"
	}
	f, err := s.Store.SetSeverityLock(r.PathValue("id"), req.Author, req.Locked)
	if err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, f)
}

type resolveRequest struct {
	Author   string `json:"author"`
	Resolved bool   `json:"resolved"`
	Reason   string `json:"reason,omitempty"`
}

func (s *Server) setResolve(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var req resolveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Author == "" {
		req.Author = "anonymous"
	}
	f, err := s.Store.SetResolve(r.PathValue("id"), req.Author, req.Resolved, req.Reason)
	if err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) updateComment(w http.ResponseWriter, r *http.Request) {
	req, err := decodeEdit(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	f, err := s.Store.UpdateComment(r.PathValue("id"), req)
	if err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) resolveConflict(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var req struct {
		Author string `json:"author"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Author == "" {
		req.Author = "anonymous"
	}
	f, err := s.Store.ResolveConflict(r.PathValue("id"), req.Author)
	if err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, f)
}

type scanRequest struct {
	Force bool `json:"force"`
}

func (s *Server) runScan(w http.ResponseWriter, r *http.Request) {
	if s.Scanner == nil {
		writeError(w, http.StatusServiceUnavailable, "scanner not configured")
		return
	}
	defer r.Body.Close()
	var req scanRequest
	_ = json.NewDecoder(r.Body).Decode(&req)

	// Scans are serialized server-side so two concurrent button presses cannot
	// interleave hash updates. The HTTP layer stays concurrent otherwise.
	scanMu.Lock()
	defer scanMu.Unlock()

	if req.Force {
		s.Scanner.SetForce(true)
		defer s.Scanner.SetForce(false)
	}
	report, err := s.Scanner.Scan()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}
