package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

type server struct {
	svc *Service
	mux *http.ServeMux
}

func newServer(svc *Service) *server {
	s := &server{svc: svc, mux: http.NewServeMux()}
	s.mux.Handle("GET /", http.FileServer(http.Dir("static")))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/rules", s.handleAddRule)
	s.mux.HandleFunc("POST /api/rules/{id}/deactivate", s.handleDeactivate)
	s.mux.HandleFunc("POST /api/rules/{id}/period", s.handlePeriod)
	s.mux.HandleFunc("POST /api/rules/{id}/revoke", s.handleRevoke)
	s.mux.HandleFunc("GET /api/rules/{id}/history", s.handleHistory)
	s.mux.HandleFunc("POST /api/recompute", s.handleRecompute)
	s.mux.HandleFunc("POST /api/explanations/{id}/edit", s.handleEdit)
	s.mux.HandleFunc("POST /api/exceptions", s.handleAddException)
	return s
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if errors.Is(err, ErrNotFound) {
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return false
	}
	return true
}

func (s *server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.GetState())
}

func (s *server) handleAddRule(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string   `json:"name"`
		Priority int      `json:"priority"`
		Regions  []string `json:"regions"`
		Start    string   `json:"start"`
		End      string   `json:"end"`
		Kind     string   `json:"kind"`
		Value    float64  `json:"value"`
	}
	if !decode(w, r, &body) {
		return
	}
	start, err1 := time.Parse("2006-01-02", body.Start)
	end, err2 := time.Parse("2006-01-02", body.End)
	if err1 != nil || err2 != nil || !start.Before(end) || len(body.Regions) == 0 || body.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid rule payload"})
		return
	}
	rule := &Rule{
		Name:     body.Name,
		Priority: body.Priority,
		Regions:  body.Regions,
		Start:    start,
		End:      end,
		Discount: Discount{Kind: body.Kind, Value: body.Value},
	}
	created, err := s.svc.AddRule(rule)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *server) handleDeactivate(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.DeactivateRule(r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetState())
}

func (s *server) handlePeriod(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Start string `json:"start"`
		End   string `json:"end"`
	}
	if !decode(w, r, &body) {
		return
	}
	start, err1 := time.Parse("2006-01-02", body.Start)
	end, err2 := time.Parse("2006-01-02", body.End)
	if err1 != nil || err2 != nil || !start.Before(end) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid period"})
		return
	}
	if err := s.svc.ChangePeriod(r.PathValue("id"), start, end); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetState())
}

func (s *server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.RevokeRule(r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetState())
}

func (s *server) handleHistory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.HistoryFor(r.PathValue("id")))
}

func (s *server) handleRecompute(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Recompute(); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetState())
}

func (s *server) handleEdit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Text == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "text required"})
		return
	}
	if err := s.svc.EditExplanation(r.PathValue("id"), body.Text); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetState())
}

func (s *server) handleAddException(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RuleID  string `json:"ruleId"`
		Region  string `json:"region"`
		Subject string `json:"subject"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.RuleID == "" || body.Region == "" || body.Subject == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ruleId/region/subject required"})
		return
	}
	exc, err := s.svc.AddException(body.RuleID, body.Region, body.Subject)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, exc)
}
