package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"configregression/internal/store"
)

func (s *Server) handleCreateRollbackPoint(w http.ResponseWriter, r *http.Request) {
	var request rollbackPointRequest
	if err := decode(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	point, err := s.store.CreateRollbackPoint(request.ScenarioID, request.Fingerprint,
		request.Note, request.BaselineEpoch, request.AffectedScenarios)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, point)
}

func (s *Server) handleListRollbackPoints(w http.ResponseWriter, r *http.Request) {
	points, err := s.store.ListRollbackPoints(r.URL.Query().Get("scenario"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, points)
}

func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	var request rollbackRequest
	if err := decode(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	point, err := s.store.Rollback(request.RollbackPointID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"rollbackPoint": point,
		"message":       "epoch advanced; later runs invalidated and cannot be reused",
	})
}

func (s *Server) handlePublish(w http.ResponseWriter, r *http.Request) {
	var request publishRequest
	if err := decode(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	release, err := s.store.Publish(request.ScenarioID, request.Fingerprint, request.RunID, request.Reused)
	if err != nil {
		status := http.StatusConflict
		if errors.Is(err, store.ErrRunInvalidated) || errors.Is(err, store.ErrNoReusableRun) {
			status = http.StatusUnprocessableEntity
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusCreated, release)
}

func (s *Server) handleReuse(w http.ResponseWriter, r *http.Request) {
	var request reuseRequest
	if err := decode(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	record, err := s.store.ReusableRun(request.ScenarioID, request.Fingerprint)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reusable": true, "run": record})
}

func (s *Server) handleListReleases(w http.ResponseWriter, r *http.Request) {
	releases, err := s.store.ListReleases(r.URL.Query().Get("scenario"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, releases)
}

func decode(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid request body: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func newRunID(scenarioID string, epoch int) string {
	buffer := make([]byte, 4)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("run-%s-%d-%d", scenarioID, epoch, time.Now().UnixNano())
	}
	return fmt.Sprintf("run-%s-e%d-%s", scenarioID, epoch, hex.EncodeToString(buffer))
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s (%s)", r.Method, r.URL.Path, time.Since(start))
	})
}
