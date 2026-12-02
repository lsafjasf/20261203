package server

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"metricqa/internal/domain"
	"metricqa/internal/mock"
)

func (s *Server) answerID(kind string) string {
	return kind + "-" + time.Now().UTC().Format("20060102T150405.000000000") + "-" +
		strconv.FormatUint(s.seq.Add(1), 10)
}

type askRequest struct {
	MetricID   string `json:"metricId"`
	SnapshotID string `json:"snapshotId,omitempty"`
}

type caliberRequest struct {
	MetricID   string `json:"metricId"`
	SnapshotID string `json:"snapshotId"`
}

func (s *Server) listMetrics(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())
	metrics := s.store.ListMetrics(user)
	snap, err := s.store.Snapshot(user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenantId":  user.TenantID,
		"snapshot":  snap,
		"metrics":   metrics,
		"stale":     s.store.SnapshotStale(snap),
		"requested": time.Now().UTC().Format(time.RFC3339),
	})
}

// resolveSnapshot 复用调用方指定的锁定快照；缺失时按租户+权限新建。
func (s *Server) resolveSnapshot(user *domain.User, snapshotID string) (*domain.Snapshot, error) {
	if snapshotID != "" {
		return s.store.CheckSnapshot(user, snapshotID)
	}
	return s.store.Snapshot(user)
}

func (s *Server) buildAnswer(user *domain.User, snap *domain.Snapshot, metric *domain.Metric, kind string) *domain.Answer {
	active := metric.ActiveVersion()
	answer := &domain.Answer{
		ID:         s.answerID(kind),
		TenantID:   user.TenantID,
		UserID:     user.ID,
		SnapshotID: snap.ID,
		MetricID:   metric.ID,
		Kind:       kind,
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
		Definition: fieldFrom(metric.ID, active, "definition", active.Definition),
		Formula:    fieldFrom(metric.ID, active, "formula", active.Formula),
		Owner:      fieldFrom(metric.ID, active, "owner", active.Owner),
		Effective:  fieldFrom(metric.ID, active, "effective", active.EffectiveFrom),
	}
	return answer
}

func sideBySide(metric *domain.Metric) []domain.VersionView {
	views := make([]domain.VersionView, 0, len(metric.Versions))
	for _, v := range metric.Versions {
		views = append(views, domain.VersionView{
			VersionID: v.ID, Status: v.Status, EffectiveFrom: v.EffectiveFrom,
			Definition: v.Definition, Formula: v.Formula, Owner: v.Owner,
			Value: v.Value, Sources: v.Sources,
		})
	}
	return views
}

func (s *Server) ask(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())
	var req askRequest
	if err := decode(r, &req); err != nil || req.MetricID == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请求体需要 metricId"))
		return
	}
	snap, err := s.resolveSnapshot(user, req.SnapshotID)
	if err != nil {
		writeError(w, http.StatusForbidden, err)
		return
	}
	// 普通问答默认读取最新锁定快照；显式传入的旧快照仅用于保留过期视图。
	if req.SnapshotID == "" || s.store.SnapshotStale(snap) {
		snap, err = s.store.Snapshot(user)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	metric, err := s.store.MetricFromSnapshot(snap, req.MetricID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	answer := s.buildAnswer(user, snap, metric, "ask")
	if s.store.SnapshotStale(snap) {
		answer.Stale = true
		answer.StaleReason = "快照目录版本落后于实时目录（回滚/负责人变更/重算后未刷新）"
	}
	if err := s.store.SaveAnswer(answer); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"answer":      answer,
		"snapshot":    snap.ID,
		"sideBySide":  sideBySide(metric),
		"snapshotOld": s.store.SnapshotStale(snap),
	})
}

func (s *Server) caliber(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())
	var req caliberRequest
	if err := decode(r, &req); err != nil || req.MetricID == "" || req.SnapshotID == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("口径追问必须携带 metricId 与 snapshotId 以锁定同一快照"))
		return
	}
	// 追问强制复用首问快照，保证分析师看到的是同一数据快照。
	snap, err := s.store.CheckSnapshot(user, req.SnapshotID)
	if err != nil {
		writeError(w, http.StatusForbidden, err)
		return
	}
	metric, err := s.store.MetricFromSnapshot(snap, req.MetricID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	answer := s.buildAnswer(user, snap, metric, "caliber")
	answer.SideBySide = sideBySide(metric)
	answer.Explanation = mock.ExplainCaliber(metric)
	if s.store.SnapshotStale(snap) {
		answer.Stale = true
		answer.StaleReason = "快照目录版本落后于实时目录（回滚/负责人变更/重算后未刷新）"
	}
	if err := s.store.SaveAnswer(answer); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"answer": answer, "snapshot": snap.ID})
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())
	answers, err := s.store.History(user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenantId": user.TenantID, "answers": answers})
}
