package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"logcluster/internal/engine"
	"logcluster/internal/model"
	"logcluster/web"
)

type Server struct {
	engine *engine.Engine
	mux    *http.ServeMux
}

func New(cluster *engine.Engine) *Server {
	server := &Server{
		engine: cluster,
		mux:    http.NewServeMux(),
	}
	server.routes()
	return server
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/stats", s.handleStats)
	s.mux.HandleFunc("GET /api/groups", s.handleGroups)
	s.mux.HandleFunc("GET /api/groups/{id}", s.handleGroup)
	s.mux.HandleFunc("GET /api/groups/{id}/events", s.handleGroupEvents)
	s.mux.HandleFunc("POST /api/logs", s.handleLogs)
	s.mux.HandleFunc("GET /api/fingerprints", s.handleFingerprints)
	s.mux.HandleFunc("GET /api/merges", s.handleMerges)
	s.mux.HandleFunc("POST /api/merges", s.handleMerge)
	s.mux.HandleFunc("POST /api/merges/{id}/split", s.handleSplit)
	s.mux.Handle("GET /", http.FileServer(http.FS(web.Files)))
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"data_dir": s.engine.DataDir(),
		"runtime":  "go1.24-compatible standard library",
	})
}

func (s *Server) handleStats(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"stats":   s.engine.Stats(),
		"buckets": s.engine.Buckets(),
	})
}

func (s *Server) handleGroups(w http.ResponseWriter, r *http.Request) {
	groups := s.engine.Groups()
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	exception := strings.TrimSpace(r.URL.Query().Get("exception_type"))
	source := strings.TrimSpace(r.URL.Query().Get("source"))
	category := strings.TrimSpace(r.URL.Query().Get("category"))
	mergedFilter := strings.TrimSpace(r.URL.Query().Get("merged"))
	sortBy := strings.TrimSpace(r.URL.Query().Get("sort"))

	filtered := make([]model.Group, 0, len(groups))
	for _, group := range groups {
		if exception != "" && !strings.EqualFold(group.ExceptionType, exception) {
			continue
		}
		if source != "" && !strings.EqualFold(group.Source, source) {
			continue
		}
		if category != "" && !strings.EqualFold(group.Classification.Category, category) {
			continue
		}
		if mergedFilter != "" {
			wantMerged, err := strconv.ParseBool(mergedFilter)
			if err == nil && group.Merged != wantMerged {
				continue
			}
		}
		if query != "" && !groupMatches(group, query) {
			continue
		}
		filtered = append(filtered, group)
	}
	sortGroups(filtered, sortBy)
	limit := parseLimit(r.URL.Query().Get("limit"), 250, 1000)
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"groups":  filtered,
		"buckets": s.engine.Buckets(),
		"stats":   s.engine.Stats(),
		"query": map[string]string{
			"q": query, "exception_type": exception, "source": source,
			"category": category, "merged": mergedFilter, "sort": sortBy,
		},
	})
}

func (s *Server) handleGroup(w http.ResponseWriter, r *http.Request) {
	group, err := s.engine.Group(r.PathValue("id"))
	if err != nil {
		writeEngineError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"group": group})
}

func (s *Server) handleGroupEvents(w http.ResponseWriter, r *http.Request) {
	limit := parseLimit(r.URL.Query().Get("limit"), 100, 1000)
	events, err := s.engine.EventsForGroup(r.PathValue("id"), limit)
	if err != nil {
		writeEngineError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"group_id": r.PathValue("id"),
		"events":   events,
	})
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		writeAPIError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "read request body: "+err.Error())
		return
	}
	inputs, err := decodeLogs(body)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	result, err := s.engine.Ingest(inputs)
	if err != nil {
		writeEngineError(w, err)
		return
	}
	status := http.StatusCreated
	if result.Accepted == 0 {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{
		"result": result,
		"stats":  s.engine.Stats(),
	})
}

func (s *Server) handleFingerprints(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"fingerprints": s.engine.Fingerprints(),
	})
}

func (s *Server) handleMerges(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"merges": s.engine.Merges(),
	})
}

type mergeRequest struct {
	SourceGroupIDs []string `json:"source_group_ids"`
	TargetGroupID  string   `json:"target_group_id"`
}

func (s *Server) handleMerge(w http.ResponseWriter, r *http.Request) {
	var request mergeRequest
	if err := decodeJSONBody(w, r, &request); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	merge, err := s.engine.Merge(request.SourceGroupIDs, request.TargetGroupID)
	if err != nil {
		writeEngineError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"merge": merge,
		"stats": s.engine.Stats(),
	})
}

func (s *Server) handleSplit(w http.ResponseWriter, r *http.Request) {
	result, err := s.engine.Split(r.PathValue("id"))
	if err != nil {
		writeEngineError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"merge":  result.Merge,
		"groups": result.Groups,
		"stats":  s.engine.Stats(),
	})
}

func decodeLogs(body []byte) ([]model.IngestInput, error) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil, errors.New("request body is empty")
	}
	if strings.HasPrefix(trimmed, "[") {
		var inputs []model.IngestInput
		if err := json.Unmarshal(body, &inputs); err != nil {
			return nil, fmt.Errorf("decode log array: %w", err)
		}
		return inputs, nil
	}
	var envelope struct {
		Logs   []model.IngestInput `json:"logs"`
		Events []model.IngestInput `json:"events"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("decode request: %w", err)
	}
	if envelope.Logs != nil {
		return envelope.Logs, nil
	}
	if envelope.Events != nil {
		return envelope.Events, nil
	}
	var input model.IngestInput
	if err := json.Unmarshal(body, &input); err != nil {
		return nil, fmt.Errorf("decode log: %w", err)
	}
	return []model.IngestInput{input}, nil
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, target any) error {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		return errors.New("Content-Type must be application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode request: %w", err)
	}
	return nil
}

func groupMatches(group model.Group, query string) bool {
	fields := []string{
		group.ID,
		group.ExceptionType,
		group.Source,
		group.Template,
		group.Summary,
		group.Classification.Category,
		group.Classification.Title,
		group.Representative.Message,
	}
	for _, record := range group.Fingerprints {
		fields = append(fields, record.Fingerprint)
	}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

func sortGroups(groups []model.Group, sortBy string) {
	switch sortBy {
	case "first_seen":
		sort.Slice(groups, func(i, j int) bool { return groups[i].FirstSeen.Before(groups[j].FirstSeen) })
	case "count":
		sort.Slice(groups, func(i, j int) bool {
			if groups[i].Count != groups[j].Count {
				return groups[i].Count > groups[j].Count
			}
			return groups[i].LastSeen.After(groups[j].LastSeen)
		})
	}
}

func parseLimit(raw string, fallback, maximum int) int {
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	if value > maximum {
		return maximum
	}
	return value
}

func writeEngineError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, engine.ErrInvalidInput):
		writeAPIError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, engine.ErrNotFound):
		writeAPIError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, engine.ErrConflict):
		writeAPIError(w, http.StatusConflict, err.Error())
	default:
		writeAPIError(w, http.StatusInternalServerError, err.Error())
	}
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
