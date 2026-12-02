package app

import (
	"net/http"
	"strconv"
	"time"

	"chartadvisor/internal/domain"
	"chartadvisor/internal/store"
)

func (s *Service) Compare(aID, bID string) (*Comparison, error) {
	var a, b *domain.Recommendation
	s.Store.Read(func(state *store.State) {
		if recommendation, ok := state.Recommendations[aID]; ok {
			a = cloneRecommendation(recommendation)
		}
		if recommendation, ok := state.Recommendations[bID]; ok {
			b = cloneRecommendation(recommendation)
		}
	})
	if a == nil {
		return nil, errorf(http.StatusNotFound, "recommendation_not_found", "未知建议 %q", aID)
	}
	if b == nil {
		return nil, errorf(http.StatusNotFound, "recommendation_not_found", "未知建议 %q", bID)
	}
	comparison := &Comparison{A: a, B: b}
	add := func(field, label, va, vb string) {
		comparison.Differences = append(comparison.Differences, Difference{Field: field, Label: label, A: va, B: vb})
	}
	add("dataVersion", "数据版本", a.Context.DataVersion, b.Context.DataVersion)
	add("dataset", "数据集", a.Context.DatasetID, b.Context.DatasetID)
	add("dimension", "维度/层级", a.Context.DimensionID+" / "+a.Context.Level, b.Context.DimensionID+" / "+b.Context.Level)
	add("dimensionVersion", "维度版本", a.Context.DimensionVersion, b.Context.DimensionVersion)
	add("goal", "分析目标", a.Context.GoalID, b.Context.GoalID)
	add("goalVersion", "目标版本", a.Context.GoalVersion, b.Context.GoalVersion)
	add("measure", "指标", a.Context.MeasureID, b.Context.MeasureID)
	add("aggregation", "聚合方式", a.Context.Aggregation, b.Context.Aggregation)
	add("status", "状态", a.Status, b.Status)
	add("outcome", "结论", a.Outcome, b.Outcome)
	add("chart", "推荐图表", chartLabel(a), chartLabel(b))
	add("score", "匹配分", strconv.Itoa(a.Score), strconv.Itoa(b.Score))
	add("sample", "样本规模", strconv.Itoa(a.SampleSize), strconv.Itoa(b.SampleSize))
	add("groups", "分组数", strconv.Itoa(a.GroupCount), strconv.Itoa(b.GroupCount))
	add("createdAt", "生成时间", formatTime(a.CreatedAt), formatTime(b.CreatedAt))
	add("invalidatedAt", "失效时间", formatTimePointer(a.InvalidatedAt), formatTimePointer(b.InvalidatedAt))
	add("invalidatedBy", "失效原因", invalidationReason(a), invalidationReason(b))
	add("supersedes", "替代旧建议", a.Supersedes, b.Supersedes)
	add("supersededBy", "被新建议替代", a.SupersededBy, b.SupersededBy)
	return comparison, nil
}

func chartLabel(recommendation *domain.Recommendation) string {
	if recommendation.Chosen == nil {
		return "无（" + recommendation.Outcome + "）"
	}
	return recommendation.Chosen.Name + " (" + recommendation.Chosen.ChartType + ")"
}

func invalidationReason(recommendation *domain.Recommendation) string {
	if recommendation.Invalidation == nil {
		return "—"
	}
	return recommendation.Invalidation.Reason
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return "—"
	}
	return value.Format(time.RFC3339)
}

func formatTimePointer(value *time.Time) string {
	if value == nil {
		return "—"
	}
	return formatTime(*value)
}
