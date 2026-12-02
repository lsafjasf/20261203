// Package mockupstream is the locally hosted model upstream. It is a plain
// net/http handler that returns deterministic status codes, malformed bodies
// and stateful recovery samples, so the gateway can be exercised without any
// external network dependency.
package mockupstream

import (
	"encoding/json"
	"net/http"
	"sync"

	"modelgateway/internal/model"
)

// Server holds the per-scenario attempt counters used by stateful samples.
type Server struct {
	mu       sync.Mutex
	counters map[string]int
}

// New builds a mock upstream with fresh recovery state.
func New() *Server {
	return &Server{counters: make(map[string]int)}
}

// Reset clears all stateful counters, used by tests and the admin endpoint.
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counters = make(map[string]int)
}

// Handler returns the HTTP handler mounted by cmd/mockupstream.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models/generate", s.handleGenerate)
	mux.HandleFunc("/admin/reset", s.handleReset)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return mux
}

type upstreamRequest struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	Scenario string `json:"scenario"`
	Model    string `json:"model"`
	Prompt   string `json:"prompt"`
}

func (s *Server) handleReset(w http.ResponseWriter, _ *http.Request) {
	s.Reset()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleGenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var inbound upstreamRequest
	if err := json.NewDecoder(r.Body).Decode(&inbound); err != nil {
		writeJSON(w, http.StatusBadRequest, model.Envelope{
			OK: false,
			Error: &model.EnvelopeError{
				Code:    "bad_json",
				Message: "mock 无法解析请求 JSON: " + err.Error(),
			},
		})
		return
	}

	attempt := s.bump(inbound.ID, inbound.Scenario)
	s.serveScenario(w, inbound, attempt)
}

func (s *Server) bump(requestID, scenario string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := requestID + "|" + scenario
	s.counters[key]++
	return s.counters[key]
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeRaw(w http.ResponseWriter, status int, contentType, body string, headers map[string]string) {
	for key, value := range headers {
		w.Header().Set(key, value)
	}
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

func validEnvelope(req upstreamRequest) model.Envelope {
	return model.Envelope{
		RequestID: req.ID,
		Version:   req.Version,
		OK:        true,
		Data:      json.RawMessage(`{"completion":"mock completion for ` + req.Scenario + `"}`),
	}
}

func errorEnvelope(req upstreamRequest, code, message string) model.Envelope {
	return model.Envelope{
		RequestID: req.ID,
		Version:   req.Version,
		OK:        false,
		Error:     &model.EnvelopeError{Code: code, Message: message},
	}
}
