package billing

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// Server wires the ledger, store and mock data into HTTP handlers.
type Server struct {
	Ledger *Ledger
	Store  *Store
	Mock   *MockData
	Now    func() time.Time
}

func NewServer(l *Ledger, s *Store, m *MockData) *Server {
	return &Server{Ledger: l, Store: s, Mock: m, Now: time.Now}
}

func (s *Server) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/billing/charge", s.handleCharge)
	mux.HandleFunc("POST /api/billing/reverse", s.handleReverse)
	mux.HandleFunc("POST /api/billing/late-usage", s.handleLateUsage)
	mux.HandleFunc("GET /api/billing/entries", s.handleEntries)
	mux.HandleFunc("GET /api/reconcile", s.handleReconcile)
	mux.HandleFunc("POST /api/reconcile/snapshot", s.handleSnapshot)
	mux.HandleFunc("GET /api/snapshots", s.handleSnapshots)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, ErrTargetMissing):
		status = http.StatusNotFound
	case errors.Is(err, ErrAlreadyReversed):
		status = http.StatusConflict
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return false
	}
	return true
}

func (s *Server) handleCharge(w http.ResponseWriter, r *http.Request) {
	var req ChargeRequest
	if !decode(w, r, &req) {
		return
	}
	entries, created, err := s.Ledger.Charge(req, s.Now())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"created": created, "entries": entries})
}

func (s *Server) handleReverse(w http.ResponseWriter, r *http.Request) {
	var req ReverseRequest
	if !decode(w, r, &req) {
		return
	}
	entry, created, err := s.Ledger.Reverse(req, s.Now())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"created": created, "entry": entry})
}

func (s *Server) handleLateUsage(w http.ResponseWriter, r *http.Request) {
	var req LateUsageRequest
	if !decode(w, r, &req) {
		return
	}
	entry, created, err := s.Ledger.BookLateUsage(req, s.Now())
	if err != nil {
		writeErr(w, err)
		return
	}
	if created {
		if err := s.Store.AppendLateUsage(entry); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"created": created, "entry": entry})
}

func (s *Server) handleEntries(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("date")
	writeJSON(w, http.StatusOK, map[string]any{"entries": s.Ledger.SortedEntries(date)})
}

func (s *Server) handleReconcile(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("date")
	if date == "" {
		date = s.Now().Format("2006-01-02")
	}
	writeJSON(w, http.StatusOK, Reconcile(s.Ledger, s.Mock, date, s.Now()))
}

func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Date string `json:"date"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Date == "" {
		req.Date = s.Now().Format("2006-01-02")
	}
	report := Reconcile(s.Ledger, s.Mock, req.Date, s.Now())
	path, err := s.Store.SaveSnapshot(report)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"snapshot": path})
}

func (s *Server) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	names, err := s.Store.Snapshots()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": names})
}
