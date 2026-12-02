package api

import (
	"errors"
	"net/http"
	"time"

	"campaignboard/internal/domain"
	"campaignboard/internal/engine"
	"campaignboard/internal/mock"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"time":    time.Now().Format(time.RFC3339),
		"runtime": "go1.24-stdlib-only",
		"dataDir": s.svc.DataDir(),
		"faults":  s.svc.Gateway().FaultState(),
	})
}

func (s *Server) handleMockChannels(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"channels": mock.Channels})
}

func (s *Server) handleMockGoals(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"goals": mock.Goals})
}

func (s *Server) handleMockSuggestions(w http.ResponseWriter, r *http.Request) {
	goal := r.URL.Query().Get("goal")
	channel := r.URL.Query().Get("channel")
	if goal == "" || channel == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "需要 goal 与 channel 查询参数")
		return
	}
	if _, ok := mock.ChannelByID(channel); !ok {
		writeError(w, http.StatusBadRequest, "invalid_input", "未知渠道: "+channel)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"creative": mock.CreativeSuggestion(goal, channel),
		"approval": mock.ApprovalSuggestion(goal, channel),
		"send":     mock.SendSuggestion(goal, channel),
	})
}

func (s *Server) handleFaultGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"faults": s.svc.Gateway().FaultState()})
}

type faultRequest struct {
	Channel string `json:"channel"`
	On      bool   `json:"on"`
}

func (s *Server) handleFaultSet(w http.ResponseWriter, r *http.Request) {
	var req faultRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	key := req.Channel
	if key == "" {
		key = "*"
	}
	if key != "*" {
		if _, ok := mock.ChannelByID(key); !ok {
			writeError(w, http.StatusBadRequest, "invalid_input", "未知渠道: "+key)
			return
		}
	}
	s.svc.Gateway().SetFault(key, req.On)
	writeJSON(w, http.StatusOK, map[string]any{"faults": s.svc.Gateway().FaultState()})
}

func (s *Server) handleCampaignList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"campaigns": s.svc.ListCampaigns()})
}

func (s *Server) handleCampaignCreate(w http.ResponseWriter, r *http.Request) {
	var in domain.CampaignInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := s.svc.CreateCampaign(in)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"campaign": c})
}

func (s *Server) handleCampaignGet(w http.ResponseWriter, r *http.Request) {
	c, err := s.svc.GetCampaign(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaign": c})
}

func (s *Server) handleDelay(w http.ResponseWriter, r *http.Request) {
	var req engine.DelayRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := s.svc.ApplyDelay(r.PathValue("id"), req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaign": c})
}

type channelDelayRequest struct {
	ChannelID string `json:"channelId"`
	Days      int    `json:"days"`
	Reason    string `json:"reason"`
	By        string `json:"by"`
}

func (s *Server) handleChannelDelay(w http.ResponseWriter, r *http.Request) {
	var req channelDelayRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := s.svc.ApplyChannelDelay(r.PathValue("id"), req.ChannelID, req.Days, req.Reason, req.By)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaign": c})
}

func (s *Server) handleTaskStart(w http.ResponseWriter, r *http.Request) {
	c, err := s.svc.StartTask(r.PathValue("id"), r.PathValue("tid"), actor(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaign": c})
}

func (s *Server) handleTaskComplete(w http.ResponseWriter, r *http.Request) {
	c, err := s.svc.CompleteTask(r.PathValue("id"), r.PathValue("tid"), actor(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaign": c})
}

func (s *Server) handleTaskExecute(w http.ResponseWriter, r *http.Request) {
	c, err := s.svc.RunTask(r.PathValue("id"), r.PathValue("tid"), actor(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaign": c})
}

func (s *Server) handleTaskMove(w http.ResponseWriter, r *http.Request) {
	var req engine.MoveRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := s.svc.MoveTask(r.PathValue("id"), r.PathValue("tid"), req.Direction, req.By)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaign": c})
}

func (s *Server) handleTaskLock(w http.ResponseWriter, r *http.Request) {
	var req engine.LockRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := s.svc.SetTaskLock(r.PathValue("id"), r.PathValue("tid"), true, req.By, req.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaign": c})
}

func (s *Server) handleTaskUnlock(w http.ResponseWriter, r *http.Request) {
	var req engine.LockRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := s.svc.SetTaskLock(r.PathValue("id"), r.PathValue("tid"), false, req.By, req.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaign": c})
}

func (s *Server) handleCompList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"points": s.svc.ListCompensations()})
}

func (s *Server) handleLockList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"records": s.svc.ListLocks()})
}

func (s *Server) handleCompAction(w http.ResponseWriter, r *http.Request) {
	var req engine.ActionRequest
	_ = decodeBody(r, &req)
	cp, c, msg, err := s.svc.ExecuteCompensation(r.PathValue("id"), r.PathValue("action"), req.By)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"compensation": cp,
		"campaign":     c,
		"ok":           msg == "",
		"message":      msg,
	})
}

func actor(r *http.Request) string {
	if v := r.Header.Get("X-Actor"); v != "" {
		return v
	}
	return "看板负责人"
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, engine.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, engine.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, engine.ErrDependency):
		writeError(w, http.StatusConflict, "dependency_not_met", err.Error())
	case errors.Is(err, engine.ErrLocked):
		writeError(w, http.StatusConflict, "task_locked", err.Error())
	case errors.Is(err, engine.ErrOrderViolation):
		writeError(w, http.StatusConflict, "order_violation", err.Error())
	case errors.Is(err, engine.ErrState):
		writeError(w, http.StatusConflict, "invalid_state", err.Error())
	case errors.Is(err, engine.ErrCompResolved):
		writeError(w, http.StatusConflict, "compensation_resolved", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
	}
}
