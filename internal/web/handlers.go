package web

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"prapproval/internal/service"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "bad_request", "message": "请求体不是合法 JSON 或包含未知字段：" + err.Error(),
		})
		return false
	}
	return true
}

func (s *Server) writeError(w http.ResponseWriter, err error) {
	var bizErr *service.Error
	if errors.As(err, &bizErr) {
		writeJSON(w, bizErr.Status, map[string]string{"error": bizErr.Code, "message": bizErr.Msg})
		return
	}
	log.Printf("unhandled error: %v", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{
		"error": "internal", "message": "服务器内部错误",
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "service": "purchase-approval", "go": "1.24-stdlib",
		"time": time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleBootstrap(w http.ResponseWriter, _ *http.Request) {
	bs, err := s.svc.Bootstrap()
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, bs)
}

type itemsRequest struct {
	Items []service.ItemInput `json:"items"`
}

func (s *Server) handlePriceRisk(w http.ResponseWriter, r *http.Request) {
	var req itemsRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	preview, err := s.svc.PreviewRisk(req.Items)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handlePathCandidates(w http.ResponseWriter, r *http.Request) {
	var req itemsRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	candidates, input, err := s.svc.PathCandidates(req.Items)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"candidates": candidates, "input": input})
}

func (s *Server) handleCreateRequisition(w http.ResponseWriter, r *http.Request) {
	var in service.SubmitInput
	if !decodeJSON(w, r, &in) {
		return
	}
	req, err := s.svc.Submit(in)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) handleListRequisitions(w http.ResponseWriter, _ *http.Request) {
	list, err := s.svc.ListRequisitions()
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"requisitions": list})
}

func (s *Server) handleGetRequisition(w http.ResponseWriter, r *http.Request) {
	detail, err := s.svc.GetDetail(r.PathValue("id"))
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	var in service.ApprovalInput
	if !decodeJSON(w, r, &in) {
		return
	}
	detail, err := s.svc.Approve(r.PathValue("id"), in)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleWithdraw(w http.ResponseWriter, r *http.Request) {
	var in service.WithdrawInput
	if r.Body != nil && r.ContentLength != 0 {
		if !decodeJSON(w, r, &in) {
			return
		}
	}
	detail, err := s.svc.Withdraw(r.PathValue("id"), in.ApplicantID)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handlePublishBudgetVersion(w http.ResponseWriter, r *http.Request) {
	var in service.PublishBudgetInput
	if !decodeJSON(w, r, &in) {
		return
	}
	result, err := s.svc.PublishBudgetVersion(in)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleAdjustBudgetVersion(w http.ResponseWriter, r *http.Request) {
	var in service.AdjustBudgetInput
	if !decodeJSON(w, r, &in) {
		return
	}
	result, err := s.svc.AdjustBudgetVersion(r.PathValue("id"), in)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleAssignApprover(w http.ResponseWriter, r *http.Request) {
	var in service.AssignApproverInput
	if !decodeJSON(w, r, &in) {
		return
	}
	result, err := s.svc.AssignApprover(r.PathValue("role"), in)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	events, err := s.svc.ListEvents(limit)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}
