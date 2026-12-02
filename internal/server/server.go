// Package server wires the HTTP API and the native review page using only the
// Go standard library.
package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"docguard/internal/detector"
	"docguard/internal/memory"
	"docguard/internal/model"
	"docguard/internal/store"
)

// Server holds the shared dependencies for every HTTP handler.
type Server struct {
	Store *store.Store
	Det   *detector.IntentDetector
	Mem   *memory.Evaluator
	Mux   *http.ServeMux
}

// New constructs the server and registers all routes.
func New(st *store.Store) *Server {
	det := detector.NewIntentDetector()
	srv := &Server{
		Store: st,
		Det:   det,
		Mem:   memory.NewEvaluator(det),
		Mux:   http.NewServeMux(),
	}
	srv.routes()
	return srv
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }

func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "cannot read request body")
		return false
	}
	if err := json.Unmarshal(body, dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

type ingestRequest struct {
	Source   string `json:"source"`
	Content  string `json:"content"`
	Operator string `json:"operator"`
}

// handleIngest scans an external document with the local mock detector. When a
// tool-call trigger or privilege-escalation intent is found, the document is
// quarantined as-is and an audit entry is recorded.
func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	var req ingestRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Source == "" || req.Content == "" {
		writeError(w, http.StatusBadRequest, "source and content are required")
		return
	}
	if req.Operator == "" {
		req.Operator = "system-ingest"
	}

	findings := s.Det.Inspect(req.Source, req.Content)
	if len(findings) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"quarantined": false,
			"message":     "no tool-call or privilege-escalation instruction detected",
		})
		return
	}

	codes := detector.Codes(findings)
	ts := nowRFC3339()
	reasons := make([]string, 0, len(findings))
	for _, f := range findings {
		reasons = append(reasons, f.Code+": "+f.Reason)
	}
	entry := model.AuditEntry{At: ts, Action: "quarantined", Operator: req.Operator,
		Detail: "external document isolated for manual review"}
	rec := &model.Record{
		ID:           newID(),
		Source:       req.Source,
		Content:      req.Content,
		Reason:       joinReasons(reasons),
		FindingCodes: codes,
		Status:       model.StatusQuarantined,
		Quarantined:  entry,
		Audit:        []model.AuditEntry{entry},
		CreatedAt:    ts,
		UpdatedAt:    ts,
	}
	if err := s.Store.Save(rec); err != nil {
		writeError(w, http.StatusInternalServerError, "persist failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"quarantined": true, "record": rec})
}

func joinReasons(reasons []string) string {
	out := ""
	for i, r := range reasons {
		if i > 0 {
			out += "; "
		}
		out += r
	}
	return out
}

// handleList serves searchable records with keyword/source/status/code filters.
func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	q := model.SearchQuery{
		Keyword: r.URL.Query().Get("q"),
		Source:  r.URL.Query().Get("source"),
		Status:  r.URL.Query().Get("status"),
		Code:    r.URL.Query().Get("code"),
	}
	writeJSON(w, http.StatusOK, map[string]any{"records": s.Store.Search(q)})
}

// handleGet returns one record and includes its memory-candidate judgement.
func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rec, err := s.Store.Get(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "record not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	candidate := s.Mem.Build(rec.Source, rec.Content)
	rec.Memory = &candidate
	writeJSON(w, http.StatusOK, rec)
}
