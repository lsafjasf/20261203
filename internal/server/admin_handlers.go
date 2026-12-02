package server

import (
	"fmt"
	"net/http"
)

type rollbackRequest struct {
	MetricID  string `json:"metricId"`
	VersionID string `json:"versionId"`
}

type ownerRequest struct {
	MetricID string `json:"metricId"`
	Owner    string `json:"owner"`
}

type recalcRequest struct {
	MetricID string `json:"metricId"`
}

func (s *Server) rollback(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())
	var req rollbackRequest
	if err := decode(r, &req); err != nil || req.MetricID == "" || req.VersionID == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请求体需要 metricId 与 versionId"))
		return
	}
	version, err := s.store.Rollback(user, req.MetricID, req.VersionID)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message": fmt.Sprintf("指标 %s 已回滚到 %s", req.MetricID, version.ID),
		"active":  version,
	})
}

func (s *Server) changeOwner(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())
	var req ownerRequest
	if err := decode(r, &req); err != nil || req.MetricID == "" || req.Owner == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请求体需要 metricId 与 owner"))
		return
	}
	oldOwner, err := s.store.ChangeOwner(user, req.MetricID, req.Owner)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message":  fmt.Sprintf("指标 %s 负责人 %s -> %s", req.MetricID, oldOwner, req.Owner),
		"oldOwner": oldOwner,
		"newOwner": req.Owner,
	})
}

func (s *Server) recalc(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())
	var req recalcRequest
	if err := decode(r, &req); err != nil || req.MetricID == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请求体需要 metricId"))
		return
	}
	affected, err := s.store.Recalc(user, req.MetricID)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message":  "重算完成，仅影响依赖闭包内的指标",
		"root":     req.MetricID,
		"affected": affected,
	})
}
