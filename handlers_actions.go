package main

import (
	"net/http"
)

func (s *server) handleCreateChapter(w http.ResponseWriter, r *http.Request) {
	var input ChapterInput
	if !decodeBody(w, r, &input) {
		return
	}
	chapter, err := s.svc.CreateChapter(input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"chapter": chapter, "state": s.svc.GetState()})
}

func (s *server) handleUpdateChapter(w http.ResponseWriter, r *http.Request) {
	var input ChapterInput
	if !decodeBody(w, r, &input) {
		return
	}
	chapter, err := s.svc.UpdateChapter(r.PathValue("id"), input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"chapter": chapter, "state": s.svc.GetState()})
}

func (s *server) handleSetLock(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Locked *bool `json:"locked"`
	}
	if !decodeBody(w, r, &body) || body.Locked == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "locked 布尔值必填"})
		return
	}
	if _, err := s.svc.SetChapterLock(r.PathValue("id"), *body.Locked); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetState())
}

func (s *server) handleSetComplete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Completed *bool `json:"completed"`
	}
	if !decodeBody(w, r, &body) || body.Completed == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "completed 布尔值必填"})
		return
	}
	if _, err := s.svc.SetChapterCompleted(r.PathValue("id"), *body.Completed); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetState())
}

func (s *server) handleMoveChapter(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Direction string `json:"direction"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Direction != "up" && body.Direction != "down" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "direction 必须是 up 或 down"})
		return
	}
	if err := s.svc.MoveChapter(r.PathValue("id"), body.Direction); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetState())
}

func (s *server) handleMockOrder(w http.ResponseWriter, r *http.Request) {
	order, report, err := s.svc.GenerateMockOrder()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"order":      order,
		"validation": report,
		"state":      s.svc.GetState(),
	})
}

func (s *server) handlePublish(w http.ResponseWriter, r *http.Request) {
	report, err := s.svc.Publish()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"validation": report, "state": s.svc.GetState()})
}

func (s *server) handleCreateVersion(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Label  string `json:"label"`
		Reason string `json:"reason"`
	}
	if r.ContentLength > 0 {
		if !decodeBody(w, r, &body) {
			return
		}
	}
	version, err := s.svc.CreateVersion(body.Label, body.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"version": version, "state": s.svc.GetState()})
}

func (s *server) handleRollback(w http.ResponseWriter, r *http.Request) {
	version, err := s.svc.RollbackVersion(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": version, "state": s.svc.GetState()})
}

func (s *server) handleResolveLegacyPath(w http.ResponseWriter, r *http.Request) {
	oldPath := r.URL.Query().Get("path")
	path, ok := s.svc.ResolveLegacyPath(oldPath)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"oldPath": oldPath, "found": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"found": true, "path": path})
}
