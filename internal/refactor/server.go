package refactor

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

type Server struct {
	store    *Store
	executor *Executor
	updater  *IncrementalUpdater
	mock     LocalMock
	static   fs.FS
}

type StateResponse struct {
	Plan               Plan                 `json:"plan"`
	Safety             SafetyReport         `json:"safety"`
	Snapshots          []DependencySnapshot `json:"snapshots"`
	VerificationTasks  []VerificationTask   `json:"verificationTasks"`
	RollbackPoints     []RollbackPoint      `json:"rollbackPoints"`
	IdempotencyRecords []IdempotencyRecord  `json:"idempotencyRecords"`
	Events             []Event              `json:"events"`
	CodeUnits          []CodeUnit           `json:"codeUnits"`
	MockSource         string               `json:"mockSource"`
	ServerTime         time.Time            `json:"serverTime"`
}

func NewServer(store *Store, executor *Executor, updater *IncrementalUpdater, mock LocalMock, static fs.FS) *Server {
	return &Server{store: store, executor: executor, updater: updater, mock: mock, static: static}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/plans", s.listPlans)
	mux.HandleFunc("GET /api/plans/{id}", s.getState)
	mux.HandleFunc("GET /api/plans/{id}/safety", s.getSafety)
	mux.HandleFunc("POST /api/plans/{id}/execute", s.execute)
	mux.HandleFunc("POST /api/plans/{id}/resume", s.resume)
	if s.static != nil {
		mux.Handle("GET /", http.FileServer(http.FS(s.static)))
	}
	return mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "runtime": "go 1.24", "storage": "json-files",
		"mock": s.mock.source(), "time": time.Now().UTC(),
	})
}

func (s *Server) listPlans(w http.ResponseWriter, _ *http.Request) {
	plans := s.store.ListPlans()
	writeJSON(w, http.StatusOK, map[string]any{"plans": plans})
}

func (s *Server) getState(w http.ResponseWriter, r *http.Request) {
	plan, err := s.store.GetPlan(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	state := StateResponse{
		Plan:               plan,
		Safety:             ValidateSafety(plan),
		Snapshots:          s.store.Snapshots(plan.ID),
		VerificationTasks:  s.store.Verifications(plan.ID),
		RollbackPoints:     s.store.Rollbacks(plan.ID),
		IdempotencyRecords: s.store.IdempotencyRecords(plan.ID),
		Events:             s.store.Events(plan.ID),
		CodeUnits:          s.updater.Units(),
		MockSource:         s.mock.source(),
		ServerTime:         time.Now().UTC(),
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) getSafety(w http.ResponseWriter, r *http.Request) {
	plan, err := s.store.GetPlan(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ValidateSafety(plan))
}

func (s *Server) execute(w http.ResponseWriter, r *http.Request) {
	s.run(w, r, true)
}

func (s *Server) resume(w http.ResponseWriter, r *http.Request) {
	s.run(w, r, false)
}

func (s *Server) run(w http.ResponseWriter, r *http.Request, allowFailureInjection bool) {
	opts := RunOptions{}
	if r.Body != nil {
		defer r.Body.Close()
		var body struct {
			FailAtStepID string `json:"failAtStepId"`
		}
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if len(strings.TrimSpace(string(raw))) > 0 {
			if err := json.Unmarshal(raw, &body); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON request body")
				return
			}
		}
		if allowFailureInjection {
			opts.FailAtStepID = body.FailAtStepID
		}
	}
	result, err := s.executor.Execute(r.Context(), r.PathValue("id"), opts)
	if err != nil {
		var safetyErr SafetyError
		switch {
		case errors.As(err, &safetyErr):
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "safety": safetyErr.Report})
		case errors.Is(err, ErrNotFound):
			writeError(w, http.StatusNotFound, "plan not found")
		default:
			writeError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "plan not found")
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
