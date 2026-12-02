package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"capacityq/internal/budget"
	"capacityq/internal/model"
	"capacityq/internal/scheduler"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleCapacity(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.sch.Snapshot(s.gen.Running()))
}

func (s *Server) handleTenants(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.sch.Snapshot(s.gen.Running()).Tenants)
}

func (s *Server) handleJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status := model.JobStatus(q.Get("status"))
	limit := 0
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	views := s.sch.Search(q.Get("q"), status, limit)
	writeJSON(w, http.StatusOK, views)
}

func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	v, err := s.sch.JobView(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleSubmit(w http.ResponseWriter, r *http.Request) {
	var req scheduler.SubmitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	v, err := s.sch.Submit(req)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, scheduler.ErrQueueFull) {
			status = http.StatusTooManyRequests
		}
		if errors.Is(err, budget.ErrUnknownTenant) {
			status = http.StatusBadRequest
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, v)
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	v, err := s.sch.Cancel(r.PathValue("id"))
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, scheduler.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleStarvations(w http.ResponseWriter, r *http.Request) {
	openOnly := r.URL.Query().Get("open") == "true" || r.URL.Query().Get("open") == "1"
	writeJSON(w, http.StatusOK, s.sch.Starvations(openOnly))
}

type mockBurstRequest struct {
	Count int `json:"count"`
}

func (s *Server) handleMockStart(w http.ResponseWriter, r *http.Request) {
	started := s.gen.Start()
	writeJSON(w, http.StatusOK, map[string]any{
		"running":   s.gen.Running(),
		"started":   started,
		"submitted": s.gen.Submitted(),
	})
}

func (s *Server) handleMockStop(w http.ResponseWriter, r *http.Request) {
	stopped := s.gen.Stop()
	writeJSON(w, http.StatusOK, map[string]any{
		"running":   s.gen.Running(),
		"stopped":   stopped,
		"submitted": s.gen.Submitted(),
	})
}

func (s *Server) handleMockBurst(w http.ResponseWriter, r *http.Request) {
	req := mockBurstRequest{Count: 5}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Count <= 0 || req.Count > 100 {
		req.Count = 5
	}
	submitted := s.gen.Burst(req.Count)
	writeJSON(w, http.StatusOK, map[string]any{
		"submitted": submitted,
		"running":   s.gen.Running(),
	})
}
