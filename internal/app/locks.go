package app

import (
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"chartadvisor/internal/domain"
	"chartadvisor/internal/store"
)

func (s *Service) Lock(request LockRequest) (*domain.Lock, error) {
	reason := strings.TrimSpace(request.Reason)
	if utf8.RuneCountInString(reason) < 4 {
		return nil, errorf(http.StatusBadRequest, "reason_required", "锁定理由至少需要 4 个字符")
	}
	var output *domain.Lock
	err := s.Store.Update(func(state *store.State) error {
		recommendation, ok := state.Recommendations[request.RecommendationID]
		if !ok {
			return errorf(http.StatusNotFound, "recommendation_not_found", "未知建议 %q", request.RecommendationID)
		}
		if recommendation.Status != "active" {
			return errorf(http.StatusConflict, "recommendation_inactive", "建议已失效，不能锁定；请基于当前版本重新生成")
		}
		if recommendation.Chosen == nil {
			return errorf(http.StatusConflict, "no_chart", "当前建议没有可锁定的图表（%s）", recommendation.Outcome)
		}
		var chosen *domain.Evaluation
		for i := range recommendation.Evaluations {
			evaluation := &recommendation.Evaluations[i]
			if evaluation.ChartType == request.ChartType && evaluation.Applicable {
				chosen = evaluation
				break
			}
		}
		if chosen == nil {
			return errorf(http.StatusBadRequest, "chart_not_applicable", "图表 %q 不在该建议的适用候选中", request.ChartType)
		}
		for _, lock := range state.Locks {
			if lock.RecommendationID == recommendation.ID && lock.ChartType == request.ChartType && lock.Status == "active" {
				return errorf(http.StatusConflict, "lock_exists", "该建议的这个图表已有有效锁定")
			}
		}
		now := s.Now()
		lock := &domain.Lock{
			ID: newID("lock"), RecommendationID: recommendation.ID,
			ChartType: chosen.ChartType, ChartName: chosen.Name, Reason: reason,
			Context: recommendation.Context, CreatedAt: now, Status: "active",
		}
		state.Locks[lock.ID] = lock
		appendEvent(state, domain.Event{
			ID: newID("evt"), Type: "chart_locked",
			Summary: "锁定图表 " + chosen.Name + "，理由：" + reason,
			At:      now, DatasetID: recommendation.Context.DatasetID,
			DimensionID: recommendation.Context.DimensionID, GoalID: recommendation.Context.GoalID,
		})
		output = cloneLock(lock)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

func (s *Service) ReleaseLock(id string) (*LockSummary, error) {
	var output *LockSummary
	err := s.Store.Update(func(state *store.State) error {
		lock, ok := state.Locks[id]
		if !ok {
			return errorf(http.StatusNotFound, "lock_not_found", "未知锁定记录 %q", id)
		}
		if lock.Status == "released" {
			return errorf(http.StatusConflict, "lock_released", "锁定记录已解除")
		}
		now := s.Now()
		lock.ReleasedAt = &now
		lock.Status = "released"
		lock.StatusDetail = "用户手动解除锁定"
		summary := summarizeLock(lock)
		output = &summary
		appendEvent(state, domain.Event{
			ID: newID("evt"), Type: "lock_released",
			Summary: "解除图表锁定：" + lock.ChartName,
			At:      now, DatasetID: lock.Context.DatasetID,
			DimensionID: lock.Context.DimensionID, GoalID: lock.Context.GoalID,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

func (s *Service) ListLocks() []LockSummary {
	var summaries []LockSummary
	s.Store.Read(func(state *store.State) {
		for _, lock := range state.Locks {
			summary := summarizeLock(lock)
			if summary.Status == "active" {
				if recommendation, ok := state.Recommendations[lock.RecommendationID]; !ok || recommendation.Status != "active" {
					summary.Status = "stale"
					summary.StatusDetail = "关联建议已失效，锁定仅保留历史"
				}
			}
			summaries = append(summaries, summary)
		}
	})
	sort.Slice(summaries, func(i, j int) bool {
		if summaries[i].Status != summaries[j].Status {
			return lockStatusRank(summaries[i].Status) < lockStatusRank(summaries[j].Status)
		}
		return summaries[i].CreatedAt.After(summaries[j].CreatedAt)
	})
	return summaries
}

func lockStatusRank(status string) int {
	switch status {
	case "active":
		return 0
	case "stale":
		return 1
	default:
		return 2
	}
}
