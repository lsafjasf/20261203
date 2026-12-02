// Package server exposes the regression system over plain net/http. It uses
// only the Go standard library and serves a native HTML/JavaScript report
// page with no external frameworks or CDN dependencies.
package server

import (
	"embed"
	"errors"
	"io/fs"
	"net/http"

	"configregression/internal/engine"
	"configregression/internal/manifest"
	"configregression/internal/mock"
	"configregression/internal/store"
)

//go:embed web/*
var webFS embed.FS

// Server wires the store, engine and local mock to HTTP routes.
type Server struct {
	store  *store.Store
	engine *engine.Engine
	mock   *mock.LocalMock
}

// New builds the HTTP handler tree.
func New(st *store.Store, eng *engine.Engine, localMock *mock.LocalMock) http.Handler {
	s := &Server{store: st, engine: eng, mock: localMock}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/scenarios", s.handleListScenarios)
	mux.HandleFunc("POST /api/manifests", s.handleSaveManifest)
	mux.HandleFunc("GET /api/manifests/{scenario}", s.handleGetManifest)
	mux.HandleFunc("POST /api/runs", s.handleRun)
	mux.HandleFunc("GET /api/runs", s.handleListRuns)
	mux.HandleFunc("GET /api/runs/{id}", s.handleGetRun)
	mux.HandleFunc("POST /api/diff", s.handleDiff)
	mux.HandleFunc("POST /api/rollback-points", s.handleCreateRollbackPoint)
	mux.HandleFunc("GET /api/rollback-points", s.handleListRollbackPoints)
	mux.HandleFunc("POST /api/rollback", s.handleRollback)
	mux.HandleFunc("POST /api/publish", s.handlePublish)
	mux.HandleFunc("POST /api/reuse", s.handleReuse)
	mux.HandleFunc("GET /api/releases", s.handleListReleases)

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", http.FileServerFS(static))
	return logging(mux)
}

type runRequest struct {
	BaselineScenarioID string             `json:"baselineScenarioId"`
	CandidateManifest  *manifest.Manifest `json:"candidateManifest"`
}

type publishRequest struct {
	ScenarioID  string `json:"scenarioId"`
	RunID       string `json:"runId"`
	Fingerprint string `json:"fingerprint"`
	Reused      bool   `json:"reused"`
}

type rollbackRequest struct {
	RollbackPointID string `json:"rollbackPointId"`
}

type rollbackPointRequest struct {
	ScenarioID        string   `json:"scenarioId"`
	Fingerprint       string   `json:"fingerprint"`
	Note              string   `json:"note"`
	BaselineEpoch     int      `json:"baselineEpoch"`
	AffectedScenarios []string `json:"affectedScenarios"`
}

type reuseRequest struct {
	ScenarioID  string `json:"scenarioId"`
	Fingerprint string `json:"fingerprint"`
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	state, err := s.store.State()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleSaveManifest(w http.ResponseWriter, r *http.Request) {
	var man manifest.Manifest
	if err := decode(r, &man); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	path, err := s.store.SaveManifest(&man)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"scenarioId":  man.ScenarioID,
		"fingerprint": man.Fingerprint(),
		"path":        path,
	})
}

func (s *Server) handleGetManifest(w http.ResponseWriter, r *http.Request) {
	man, err := s.store.LoadManifest(r.PathValue("scenario"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, man)
}

func (s *Server) handleListScenarios(w http.ResponseWriter, _ *http.Request) {
	scenarios, err := s.store.ListScenarios()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, scenarios)
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	var request runRequest
	if err := decode(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if request.CandidateManifest == nil {
		writeError(w, http.StatusBadRequest, errors.New("candidateManifest is required"))
		return
	}
	baseline, err := s.store.LoadManifest(request.BaselineScenarioID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	epoch, err := s.store.CurrentEpoch()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	runID := newRunID(request.CandidateManifest.ScenarioID, epoch)
	record, err := s.engine.Run(runID, epoch, baseline, request.CandidateManifest)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SaveRun(record); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if _, err := s.store.SaveManifest(request.CandidateManifest); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, record)
}

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	scenario := r.URL.Query().Get("scenario")
	records, err := s.store.ListRuns(scenario)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, records)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	record, err := s.store.GetRun(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	var request runRequest
	if err := decode(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	baseline, err := s.store.LoadManifest(request.BaselineScenarioID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, engine.Diff(baseline, request.CandidateManifest))
}
