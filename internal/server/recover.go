package server

import (
	"encoding/json"
	"net/http"
)

type recoverRequest struct {
	Token  string `json:"token"`
	Reason string `json:"reason"`
}

// auditorIdentity enforces the auditor role and returns the auditor name.
func auditorIdentity(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.Header.Get("X-Role") != "auditor" {
		writeErr(w, http.StatusForbidden, "recovery mappings are restricted to auditors")
		return "", false
	}
	name := r.Header.Get("X-Auditor")
	if name == "" {
		writeErr(w, http.StatusBadRequest, "missing X-Auditor header")
		return "", false
	}
	return name, true
}

// handleRecover returns the original fragment for a token, auditors only.
// Every attempt is appended to the access log with the stated reason.
func (s *Server) handleRecover(w http.ResponseWriter, r *http.Request) {
	auditor, ok := auditorIdentity(w, r)
	if !ok {
		return
	}
	var req recoverRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.Token == "" || req.Reason == "" {
		writeErr(w, http.StatusBadRequest, "token and reason are required")
		return
	}
	original, found, err := s.st.Recover(auditor, req.Token, req.Reason)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeErr(w, http.StatusNotFound, "no mapping for token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": req.Token, "original": original})
}

// handleAccessLog lists auditor recovery attempts, auditors only.
func (s *Server) handleAccessLog(w http.ResponseWriter, r *http.Request) {
	if _, ok := auditorIdentity(w, r); !ok {
		return
	}
	log, err := s.st.AccessLog()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"access_log": log})
}
