package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
)

type server struct {
	svc     *Service
	dataDir string
	mux     *http.ServeMux
}

func newServer(svc *Service, dataDir string) *server {
	s := &server{svc: svc, dataDir: dataDir, mux: http.NewServeMux()}
	s.mux.Handle("GET /", staticHandler())

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("PUT /api/course", s.handleUpdateCourse)
	s.mux.HandleFunc("POST /api/objectives", s.handleUpsertObjective)
	s.mux.HandleFunc("POST /api/objectives/change", s.handleChangeObjectives)
	s.mux.HandleFunc("POST /api/objectives/recompute", s.handleRecomputeObjectives)

	s.mux.HandleFunc("POST /api/chapters", s.handleCreateChapter)
	s.mux.HandleFunc("PUT /api/chapters/{id}", s.handleUpdateChapter)
	s.mux.HandleFunc("POST /api/chapters/{id}/lock", s.handleSetLock)
	s.mux.HandleFunc("POST /api/chapters/{id}/complete", s.handleSetComplete)
	s.mux.HandleFunc("POST /api/chapters/{id}/move", s.handleMoveChapter)

	s.mux.HandleFunc("POST /api/mock/order", s.handleMockOrder)
	s.mux.HandleFunc("POST /api/publish", s.handlePublish)
	s.mux.HandleFunc("POST /api/versions", s.handleCreateVersion)
	s.mux.HandleFunc("POST /api/versions/{id}/rollback", s.handleRollback)
	s.mux.HandleFunc("GET /api/legacy-paths/resolve", s.handleResolveLegacyPath)
	s.mux.HandleFunc("GET /api/files/{name}", s.handleFile)
	return s
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, err error) {
	var validationErr *ValidationError
	if errors.As(err, &validationErr) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":      err.Error(),
			"validation": validationErr.Report,
		})
		return
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrInvalidInput):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrProtected), errors.Is(err, ErrCycleBlock):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
}

func decodeBody(w http.ResponseWriter, r *http.Request, value any) bool {
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(value); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求 JSON 无效: " + err.Error()})
		return false
	}
	return true
}

func (s *server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.GetState())
}

func (s *server) handleUpdateCourse(w http.ResponseWriter, r *http.Request) {
	var input CourseInput
	if !decodeBody(w, r, &input) {
		return
	}
	if _, err := s.svc.UpdateCourse(input); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetState())
}

func (s *server) handleUpsertObjective(w http.ResponseWriter, r *http.Request) {
	var input ObjectiveInput
	if !decodeBody(w, r, &input) {
		return
	}
	objective, report, err := s.svc.UpsertObjective(input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"objective": objective,
		"report":    report,
		"state":     s.svc.GetState(),
	})
}

func (s *server) handleChangeObjectives(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ObjectiveIDs []string `json:"objectiveIds"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	report, err := s.svc.SetCourseObjectives(body.ObjectiveIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": report, "state": s.svc.GetState()})
}

func (s *server) handleRecomputeObjectives(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ObjectiveIDs []string `json:"objectiveIds"`
		Reason       string   `json:"reason"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	reason := body.Reason
	if reason == "" {
		reason = "manual-objective-recompute"
	}
	report, err := s.svc.RecomputeObjectives(body.ObjectiveIDs, reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": report, "state": s.svc.GetState()})
}

func (s *server) handleFile(w http.ResponseWriter, r *http.Request) {
	path, ok := s.svc.store.JSONPath(r.PathValue("name"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "未知 JSON 文件"})
		return
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "JSON 文件尚未生成"})
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(data)
}
