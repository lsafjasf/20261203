package gateway

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"

	"modelgateway/internal/model"
	"modelgateway/internal/scenarios"
)

//go:embed web/*
var webFS embed.FS

// Server exposes the gateway over HTTP.
type Server struct {
	engine *Engine
	store  *Store
	mux    *http.ServeMux
}

// NewServer wires routes against the given engine and store.
func NewServer(engine *Engine, store *Store) *Server {
	s := &Server{engine: engine, store: store, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("/v1/gateway/invoke", s.handleInvoke)
	s.mux.HandleFunc("/v1/gateway/records", s.handleRecords)
	s.mux.HandleFunc("/v1/gateway/records/{id}", s.handleRecordByID)
	s.mux.HandleFunc("/v1/gateway/manual", s.handleManual)
	s.mux.HandleFunc("/v1/gateway/manual/{id}", s.handleManualResolve)
	s.mux.HandleFunc("/v1/scenarios", s.handleScenarios)
	s.mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("/", http.FileServer(http.FS(static)))
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

type invokeRequest struct {
	ID       string         `json:"id"`
	Version  string         `json:"version"`
	Scenario string         `json:"scenario"`
	Model    string         `json:"model"`
	Prompt   string         `json:"prompt"`
	Params   map[string]any `json:"parameters"`
}

type invokeResponse struct {
	RequestID     string          `json:"request_id"`
	FinalCategory string          `json:"final_category"`
	RetrySafety   string          `json:"retry_safety"`
	Disposition   string          `json:"disposition"`
	NeedsManual   bool            `json:"needs_manual"`
	ManualReason  string          `json:"manual_reason,omitempty"`
	AttemptCount  int             `json:"attempt_count"`
	FinalResponse *model.Envelope `json:"final_response,omitempty"`
	Record        *model.Record   `json:"record"`
}

func (s *Server) handleInvoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	var inbound invokeRequest
	if err := json.NewDecoder(r.Body).Decode(&inbound); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	if inbound.Scenario == "" {
		writeError(w, http.StatusBadRequest, "缺少 scenario 字段")
		return
	}
	if !scenarios.Exists(inbound.Scenario) {
		writeError(w, http.StatusBadRequest, "未知 scenario: "+inbound.Scenario)
		return
	}
	if inbound.ID == "" {
		inbound.ID = newRequestID()
	}
	if inbound.Version == "" {
		inbound.Version = "v1"
	}

	req := model.Request{
		ID:          inbound.ID,
		Version:     inbound.Version,
		Scenario:    inbound.Scenario,
		Model:       inbound.Model,
		Prompt:      inbound.Prompt,
		Parameters:  inbound.Params,
		RequestedAt: timeNow(),
	}

	record, err := s.engine.Execute(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "记录处置失败: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, invokeResponse{
		RequestID:     record.Request.ID,
		FinalCategory: record.FinalCategory,
		RetrySafety:   record.RetrySafety,
		Disposition:   record.Disposition,
		NeedsManual:   record.NeedsManual,
		ManualReason:  record.ManualReason,
		AttemptCount:  len(record.Attempts),
		FinalResponse: record.FinalResponse,
		Record:        record,
	})
}

func (s *Server) handleScenarios(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, scenarios.Catalog(func(category string) string {
		return model.RetrySafety[category]
	}))
}

func (s *Server) handleRecords(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	paths, err := s.store.ListRecords()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type summary struct {
		RequestID     string `json:"request_id"`
		FinalCategory string `json:"final_category"`
		RetrySafety   string `json:"retry_safety"`
		Disposition   string `json:"disposition"`
		NeedsManual   bool   `json:"needs_manual"`
		AttemptCount  int    `json:"attempt_count"`
		RecordFile    string `json:"record_file"`
	}
	items := make([]summary, 0, len(paths))
	for _, path := range paths {
		record, err := s.store.ReadRecord(requestIDFromPath(path))
		if err != nil {
			continue
		}
		items = append(items, summary{
			RequestID:     record.Request.ID,
			FinalCategory: record.FinalCategory,
			RetrySafety:   record.RetrySafety,
			Disposition:   record.Disposition,
			NeedsManual:   record.NeedsManual,
			AttemptCount:  len(record.Attempts),
			RecordFile:    record.Request.ID + ".json",
		})
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleRecordByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	record, err := s.store.ReadRecord(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "记录不存在: "+id)
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func (s *Server) handleManual(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.store.ListManual()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, items)
	default:
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET")
	}
}

func (s *Server) handleManualResolve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	id := r.PathValue("id")
	var body struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	item, err := s.store.ResolveManual(id, body.Note)
	if err != nil {
		writeError(w, http.StatusNotFound, "人工队列中不存在该请求: "+id)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func newRequestID() string {
	return fmt.Sprintf("req-%d", timeNow().UnixNano())
}

func requestIDFromPath(path string) string {
	name := path
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			name = path[i+1:]
			break
		}
	}
	return trimExtension(name)
}

func trimExtension(name string) string {
	for i := len(name) - 1; i >= 0; i-- {
		if name[i] == '.' {
			return name[:i]
		}
	}
	return name
}

func trimSlash(value string) string {
	for len(value) > 0 && value[len(value)-1] == '/' {
		value = value[:len(value)-1]
	}
	return value
}
