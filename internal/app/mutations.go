package app

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"chartadvisor/internal/domain"
	"chartadvisor/internal/seed"
	"chartadvisor/internal/store"
)

func (s *Service) RefreshDataset(id string, request RefreshRequest) (*MutationReport, error) {
	var report *MutationReport
	err := s.Store.Update(func(state *store.State) error {
		dataset, ok := state.Datasets[id]
		if !ok {
			return errorf(http.StatusNotFound, "dataset_not_found", "未知数据集 %q", id)
		}
		rowCount := request.RowCount
		if rowCount == 0 {
			rowCount = len(dataset.Rows)
		}
		if rowCount < 1 || rowCount > 5000 {
			return errorf(http.StatusBadRequest, "invalid_row_count", "样本条数需在 1–5000 之间")
		}
		seedText := strings.TrimSpace(request.Seed)
		if seedText == "" {
			seedText = fmt.Sprintf("%s-r%d", dataset.Seed, dataset.Revision+1)
		}
		oldVersion := dataset.Version
		now := s.Now()
		dataset.Rows = seed.GenerateRows(dataset, seedText, rowCount)
		dataset.Seed = seedText
		dataset.BaseRows = rowCount
		dataset.Revision++
		dataset.UpdatedAt = now
		dataset.Version = seed.ComputeVersion(dataset)
		reason := fmt.Sprintf("源数据刷新：%s → %s", oldVersion, dataset.Version)
		event := domain.Event{
			ID: newID("evt"), Type: "source_data_changed", Summary: reason,
			At: now, DatasetID: dataset.ID,
		}
		invalidated, locks, unaffected := invalidateMatching(state, func(recommendation *domain.Recommendation) bool {
			return recommendation.Context.DatasetID == dataset.ID
		}, "源数据版本变更", event.ID, now)
		event.InvalidatedIDs = idsOf(invalidated)
		appendEvent(state, event)
		report = &MutationReport{
			Event: event, Invalidated: invalidated, LocksAffected: locks, Unaffected: unaffected,
			Detail: map[string]string{
				"datasetId": dataset.ID, "oldVersion": oldVersion, "newVersion": dataset.Version,
				"rowCount": fmt.Sprintf("%d", rowCount),
			},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}

func (s *Service) UpdateDimension(id string, request DimensionUpdateRequest) (*MutationReport, error) {
	levels, err := normalizeLevels(request.Levels)
	if err != nil {
		return nil, err
	}
	var report *MutationReport
	err = s.Store.Update(func(state *store.State) error {
		var dimensions []*domain.Dimension
		for _, dataset := range state.Datasets {
			dimension, ok := findDimension(dataset, id)
			if !ok {
				continue
			}
			if !isPrefix(levels, dimension.AvailableLevels) {
				return errorf(http.StatusBadRequest, "invalid_levels",
					"层级 %v 不是维度“%s”可启用层级 %v 的前缀", levels, dimension.Name, dimension.AvailableLevels)
			}
			dimensions = append(dimensions, dimension)
		}
		if len(dimensions) == 0 {
			return errorf(http.StatusNotFound, "dimension_not_found", "未知维度 %q", id)
		}
		oldLevels := append([]string(nil), dimensions[0].Levels...)
		now := s.Now()
		for _, dimension := range dimensions {
			dimension.Levels = append([]string(nil), levels...)
			dimension.Version = seed.DimensionVersion(*dimension)
		}
		reason := fmt.Sprintf("维度层级调整：%s → %s", strings.Join(oldLevels, " > "), strings.Join(levels, " > "))
		event := domain.Event{
			ID: newID("evt"), Type: "dimension_hierarchy_changed", Summary: reason,
			At: now, DimensionID: id,
		}
		invalidated, locks, unaffected := invalidateMatching(state, func(recommendation *domain.Recommendation) bool {
			return recommendation.Context.DimensionID == id
		}, "维度层级变更", event.ID, now)
		event.InvalidatedIDs = idsOf(invalidated)
		appendEvent(state, event)
		report = &MutationReport{
			Event: event, Invalidated: invalidated, LocksAffected: locks, Unaffected: unaffected,
			Detail: map[string]string{
				"dimensionId": id, "oldLevels": strings.Join(oldLevels, " > "),
				"newLevels": strings.Join(levels, " > "), "newVersion": dimensions[0].Version,
			},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}

func (s *Service) UpdateGoal(id string, request GoalUpdateRequest) (*MutationReport, error) {
	description := strings.TrimSpace(request.Description)
	if description == "" {
		return nil, errorf(http.StatusBadRequest, "invalid_goal", "目标说明不能为空")
	}
	var report *MutationReport
	err := s.Store.Update(func(state *store.State) error {
		goal, ok := state.Goals[id]
		if !ok {
			return errorf(http.StatusNotFound, "goal_not_found", "未知分析目标 %q", id)
		}
		oldVersion := goal.Version
		oldDescription := goal.Description
		goal.Description = description
		goal.Note = strings.TrimSpace(request.Note)
		if goal.Note == "" {
			goal.Note = "manual revision"
		}
		goal.UpdatedAt = s.Now()
		goal.Version = seed.GoalVersion(*goal)
		if goal.Version == oldVersion {
			return errorf(http.StatusBadRequest, "goal_unchanged", "目标说明未变化，未触发失效")
		}
		now := goal.UpdatedAt
		reason := fmt.Sprintf("目标定义修订：%s %s → %s", goal.Name, oldVersion, goal.Version)
		event := domain.Event{
			ID: newID("evt"), Type: "goal_definition_changed", Summary: reason,
			At: now, GoalID: goal.ID,
		}
		invalidated, locks, unaffected := invalidateMatching(state, func(recommendation *domain.Recommendation) bool {
			return recommendation.Context.GoalID == goal.ID
		}, "分析目标定义变更", event.ID, now)
		event.InvalidatedIDs = idsOf(invalidated)
		appendEvent(state, event)
		report = &MutationReport{
			Event: event, Invalidated: invalidated, LocksAffected: locks, Unaffected: unaffected,
			Detail: map[string]string{
				"goalId": goal.ID, "oldVersion": oldVersion, "newVersion": goal.Version,
				"oldDescription": oldDescription, "newDescription": description,
			},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}

func invalidateMatching(state *store.State, predicate func(*domain.Recommendation) bool, reason, eventID string, at time.Time) ([]RecommendationSummary, []LockSummary, int) {
	activeTotal := 0
	for _, recommendation := range state.Recommendations {
		if recommendation.Status == "active" {
			activeTotal++
		}
	}
	var invalidated []RecommendationSummary
	var locks []LockSummary
	for _, recommendation := range state.Recommendations {
		if recommendation.Status != "active" || !predicate(recommendation) {
			continue
		}
		invalidatedAt := at
		recommendation.Status = "invalidated"
		recommendation.InvalidatedAt = &invalidatedAt
		recommendation.Invalidation = &domain.Invalidation{Reason: reason, EventID: eventID, At: at}
		invalidated = append(invalidated, summarize(recommendation))
		for _, lock := range state.Locks {
			if lock.RecommendationID != recommendation.ID || lock.Status != "active" {
				continue
			}
			lock.Status = "stale"
			lock.StatusDetail = "关联建议已失效：" + reason
			locks = append(locks, summarizeLock(lock))
		}
	}
	sort.Slice(invalidated, func(i, j int) bool {
		return invalidated[i].CreatedAt.After(invalidated[j].CreatedAt)
	})
	sort.Slice(locks, func(i, j int) bool {
		return locks[i].CreatedAt.After(locks[j].CreatedAt)
	})
	return invalidated, locks, activeTotal - len(invalidated)
}

func summarizeLock(lock *domain.Lock) LockSummary {
	return LockSummary{
		ID: lock.ID, RecommendationID: lock.RecommendationID,
		ChartType: lock.ChartType, ChartName: lock.ChartName, Reason: lock.Reason,
		Context: lock.Context, Status: lock.Status, StatusDetail: lock.StatusDetail,
		CreatedAt: lock.CreatedAt,
	}
}

func idsOf(summaries []RecommendationSummary) []string {
	ids := make([]string, 0, len(summaries))
	for _, summary := range summaries {
		ids = append(ids, summary.ID)
	}
	return ids
}

func isPrefix(prefix, values []string) bool {
	if len(prefix) > len(values) {
		return false
	}
	for i := range prefix {
		if prefix[i] != values[i] {
			return false
		}
	}
	return true
}
