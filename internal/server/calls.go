package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"redactd/internal/mock"
	"redactd/internal/redact"
	"redactd/internal/store"
)

type createCallRequest struct {
	ToolID  string `json:"tool_id"`
	Caller  string `json:"caller"`
	Model   string `json:"model"`
	Purpose string `json:"purpose"`
}

// handleCreateCall runs one mock tool result through the redaction pipeline.
// The redacted payload is what would enter the model context; on redaction
// failure the tool result is terminated and never leaves the pipeline.
func (s *Server) handleCreateCall(w http.ResponseWriter, r *http.Request) {
	var req createCallRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	tool, ok := mock.Get(req.ToolID)
	if !ok {
		writeErr(w, http.StatusNotFound, "unknown tool_id")
		return
	}
	policies, err := s.st.Policies()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	scope := redact.Scope{Caller: req.Caller, Model: req.Model, Purpose: req.Purpose}
	callID := newID("call")
	auditID := newID("aud")
	now := time.Now().UTC()

	rec := store.CallRecord{
		CallID: callID, AuditID: auditID, Time: now,
		Tool: tool.ID, ToolName: tool.Name,
		Caller: req.Caller, Model: req.Model, Purpose: req.Purpose,
	}
	audit := store.AuditRecord{
		AuditID: auditID, CallID: callID, Time: now,
		Tool: tool.ID, Caller: req.Caller, Model: req.Model, Purpose: req.Purpose,
	}

	res, err := redact.Apply(tool.Payload, policies, scope)
	if err != nil {
		if !errors.Is(err, redact.ErrRedactionFailed) {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		rec.Status = "terminated"
		rec.Error = err.Error()
		audit.Status = "terminated"
		audit.Error = err.Error()
	} else {
		rec.Status = "redacted"
		rec.Hits = res.Hits
		rec.Redacted = res.Redacted
		audit.Status = "redacted"
		audit.Hits = res.Hits
		seen := map[string]bool{}
		for _, h := range res.Hits {
			if !seen[h.PolicyID] {
				seen[h.PolicyID] = true
				audit.Policies = append(audit.Policies, h.PolicyID)
			}
		}
		if merr := s.st.SaveMappings(callID, res.Mappings); merr != nil {
			writeErr(w, http.StatusInternalServerError, merr.Error())
			return
		}
	}
	if err := s.st.AppendAudit(audit); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.st.AppendCall(rec); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleCalls(w http.ResponseWriter, r *http.Request) {
	calls, err := s.st.Calls()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"calls": calls})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	records, err := s.st.Audits()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"audit": records})
}
