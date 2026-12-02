package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"chartadvisor/internal/catalog"
	"chartadvisor/internal/domain"
	"chartadvisor/internal/engine"
	"chartadvisor/internal/seed"
	"chartadvisor/internal/store"
)

type Service struct {
	Store        *store.Store
	Catalog      *catalog.Mock
	Engine       *engine.Engine
	Policy       engine.Policy
	Aggregations []domain.Aggregation
	Now          func() time.Time
}

func New(storeInstance *store.Store) *Service {
	catalogMock := catalog.NewMock()
	return &Service{
		Store: storeInstance, Catalog: catalogMock,
		Engine:       engine.New(catalogMock),
		Policy:       engine.Policy{MinRecommendationSamples: 10, MaxPreviewGroups: 16},
		Aggregations: seed.Aggregations(),
		Now:          func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) Meta() Meta {
	meta := Meta{
		App: "chart-advisor", GeneratedAt: s.Now(), Catalog: s.Catalog.Response(),
		Aggregations: s.Aggregations,
		Policy: PolicyView{
			MinRecommendationSamples: s.Policy.MinRecommendationSamples,
			MaxPreviewGroups:         s.Policy.MaxPreviewGroups,
			VersionRule:              "建议绑定数据、维度层级与目标版本；跨版本请求返回 409，旧建议只进入历史比较。",
			SampleRule:               "样本低于门槛时不生成强制推荐，仅展示候选图型与未满足条件。",
		},
	}
	s.Store.Read(func(state *store.State) {
		for _, dataset := range state.Datasets {
			meta.Datasets = append(meta.Datasets, datasetView(dataset))
		}
		for _, goal := range state.Goals {
			meta.Goals = append(meta.Goals, *goal)
		}
	})
	sort.Slice(meta.Datasets, func(i, j int) bool { return meta.Datasets[i].ID < meta.Datasets[j].ID })
	sort.Slice(meta.Goals, func(i, j int) bool { return meta.Goals[i].ID < meta.Goals[j].ID })
	return meta
}

func (s *Service) Generate(request GenerateRequest) (*domain.Recommendation, error) {
	var output *domain.Recommendation
	err := s.Store.Update(func(state *store.State) error {
		dataset, ok := state.Datasets[request.DatasetID]
		if !ok {
			return errorf(http.StatusNotFound, "dataset_not_found", "未知数据集 %q", request.DatasetID)
		}
		if err := requireVersion("数据", request.DataVersion, dataset.Version); err != nil {
			return err
		}
		dimension, ok := findDimension(dataset, request.DimensionID)
		if !ok {
			return errorf(http.StatusNotFound, "dimension_not_found", "数据集 %q 中没有维度 %q", dataset.ID, request.DimensionID)
		}
		if err := requireVersion("维度层级", request.DimensionVersion, dimension.Version); err != nil {
			return err
		}
		goal, ok := state.Goals[request.GoalID]
		if !ok {
			return errorf(http.StatusNotFound, "goal_not_found", "未知分析目标 %q", request.GoalID)
		}
		if err := requireVersion("分析目标", request.GoalVersion, goal.Version); err != nil {
			return err
		}
		measure, ok := findMeasure(dataset, request.MeasureID)
		if !ok {
			return errorf(http.StatusNotFound, "measure_not_found", "数据集 %q 中没有指标 %q", dataset.ID, request.MeasureID)
		}
		aggregation, ok := s.findAggregation(request.Aggregation)
		if !ok {
			return errorf(http.StatusBadRequest, "aggregation_not_found", "未知聚合方式 %q", request.Aggregation)
		}
		levelIndex := indexOf(dimension.Levels, request.Level)
		if levelIndex < 0 {
			return errorf(http.StatusBadRequest, "level_not_active", "层级 %q 不在维度 %q 的当前层级中", request.Level, dimension.Name)
		}
		context := domain.Context{
			DatasetID: dataset.ID, DataVersion: dataset.Version,
			DimensionID: dimension.ID, DimensionVersion: dimension.Version,
			Level: request.Level, GoalID: goal.ID, GoalVersion: goal.Version,
			MeasureID: measure.ID, Aggregation: aggregation.ID,
		}
		for _, existing := range state.Recommendations {
			if existing.Context.Key() == context.Key() && existing.Status == "active" {
				output = cloneRecommendation(existing)
				return nil
			}
		}
		generation := 1
		for _, existing := range state.Recommendations {
			if existing.Context.Key() == context.Key() {
				generation++
			}
		}
		now := s.Now()
		result := s.Engine.Evaluate(dataset, *dimension, *goal, measure, aggregation, request.Level, s.Policy)
		recommendation := &domain.Recommendation{
			ID: recommendationID(context.Key(), generation), Context: context,
			Status: "active", Outcome: result.Outcome, Chosen: result.Chosen,
			Score: result.Score, SampleSize: result.SampleSize, GroupCount: result.GroupCount,
			Evaluations: result.Evaluations, Explanation: result.Explanation,
			Preview: result.Preview, CreatedAt: now, Generation: generation,
		}
		if latest := latestLogical(state, context.LogicalKey()); latest != nil {
			recommendation.Supersedes = latest.ID
			latest.SupersededBy = recommendation.ID
		}
		state.Recommendations[recommendation.ID] = recommendation
		summary := fmt.Sprintf("生成建议 %s：%s / %s / %s", recommendation.ID, dataset.Name, dimension.Name, goal.Name)
		if recommendation.Chosen != nil {
			summary += " → " + recommendation.Chosen.Name
		} else {
			summary += " → 暂不推荐（" + recommendation.Outcome + "）"
		}
		appendEvent(state, domain.Event{
			ID: newID("evt"), Type: "recommendation_generated", Summary: summary,
			At: now, DatasetID: dataset.ID, DimensionID: dimension.ID, GoalID: goal.ID,
		})
		output = cloneRecommendation(recommendation)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

func (s *Service) GetRecommendation(id string) (*domain.Recommendation, error) {
	var output *domain.Recommendation
	s.Store.Read(func(state *store.State) {
		if recommendation, ok := state.Recommendations[id]; ok {
			output = cloneRecommendation(recommendation)
		}
	})
	if output == nil {
		return nil, errorf(http.StatusNotFound, "recommendation_not_found", "未知建议 %q", id)
	}
	return output, nil
}

func (s *Service) ListRecommendations(filter RecommendationFilter) []RecommendationSummary {
	var summaries []RecommendationSummary
	s.Store.Read(func(state *store.State) {
		for _, recommendation := range state.Recommendations {
			if filter.DatasetID != "" && recommendation.Context.DatasetID != filter.DatasetID {
				continue
			}
			if filter.DimensionID != "" && recommendation.Context.DimensionID != filter.DimensionID {
				continue
			}
			if filter.GoalID != "" && recommendation.Context.GoalID != filter.GoalID {
				continue
			}
			if filter.Status != "" && recommendation.Status != filter.Status {
				continue
			}
			if filter.LogicalKey != "" && recommendation.Context.LogicalKey() != filter.LogicalKey {
				continue
			}
			summaries = append(summaries, summarize(recommendation))
		}
	})
	sort.Slice(summaries, func(i, j int) bool {
		if summaries[i].CreatedAt.Equal(summaries[j].CreatedAt) {
			return summaries[i].ID > summaries[j].ID
		}
		return summaries[i].CreatedAt.After(summaries[j].CreatedAt)
	})
	return summaries
}

func (s *Service) ListFullRecommendations(filter RecommendationFilter) []*domain.Recommendation {
	var recommendations []*domain.Recommendation
	s.Store.Read(func(state *store.State) {
		for _, recommendation := range state.Recommendations {
			if filter.DatasetID != "" && recommendation.Context.DatasetID != filter.DatasetID {
				continue
			}
			if filter.DimensionID != "" && recommendation.Context.DimensionID != filter.DimensionID {
				continue
			}
			if filter.GoalID != "" && recommendation.Context.GoalID != filter.GoalID {
				continue
			}
			if filter.Status != "" && recommendation.Status != filter.Status {
				continue
			}
			if filter.LogicalKey != "" && recommendation.Context.LogicalKey() != filter.LogicalKey {
				continue
			}
			recommendations = append(recommendations, cloneRecommendation(recommendation))
		}
	})
	sort.Slice(recommendations, func(i, j int) bool {
		return recommendations[i].CreatedAt.After(recommendations[j].CreatedAt)
	})
	return recommendations
}

func (s *Service) ListEvents() []domain.Event {
	var events []domain.Event
	s.Store.Read(func(state *store.State) {
		events = append(events, state.Events...)
	})
	sort.Slice(events, func(i, j int) bool { return events[i].At.After(events[j].At) })
	return events
}

func (s *Service) findAggregation(id string) (domain.Aggregation, bool) {
	for _, aggregation := range s.Aggregations {
		if aggregation.ID == id {
			return aggregation, true
		}
	}
	return domain.Aggregation{}, false
}

func requireVersion(label, provided, current string) error {
	if provided == "" {
		return errorf(http.StatusBadRequest, "version_required", "必须提供%s版本，服务拒绝在版本不明时生成建议", label)
	}
	if provided != current {
		return errorf(http.StatusConflict, "version_conflict", "%s版本已变更（提交 %s，当前 %s）；请刷新后重新生成，禁止混用数据版本", label, provided, current)
	}
	return nil
}

func recommendationID(key string, generation int) string {
	sum := sha256.Sum256([]byte(key + "#" + strconv.Itoa(generation)))
	return "rec-" + hex.EncodeToString(sum[:])[:12]
}

func datasetView(dataset *domain.Dataset) DatasetView {
	return DatasetView{
		ID: dataset.ID, Name: dataset.Name, Description: dataset.Description,
		Version: dataset.Version, Revision: dataset.Revision, UpdatedAt: dataset.UpdatedAt,
		RowCount:   len(dataset.Rows),
		Dimensions: append([]domain.Dimension(nil), dataset.Dimensions...),
		Measures:   append([]domain.Measure(nil), dataset.Measures...),
	}
}

func findDimension(dataset *domain.Dataset, id string) (*domain.Dimension, bool) {
	for i := range dataset.Dimensions {
		if dataset.Dimensions[i].ID == id {
			return &dataset.Dimensions[i], true
		}
	}
	return nil, false
}

func findMeasure(dataset *domain.Dataset, id string) (domain.Measure, bool) {
	for _, measure := range dataset.Measures {
		if measure.ID == id {
			return measure, true
		}
	}
	return domain.Measure{}, false
}

func indexOf(values []string, target string) int {
	for i, value := range values {
		if value == target {
			return i
		}
	}
	return -1
}

func summarize(recommendation *domain.Recommendation) RecommendationSummary {
	summary := RecommendationSummary{
		ID: recommendation.ID, Context: recommendation.Context,
		Outcome: recommendation.Outcome, Score: recommendation.Score,
		SampleSize: recommendation.SampleSize, GroupCount: recommendation.GroupCount,
		CreatedAt: recommendation.CreatedAt,
	}
	if recommendation.Chosen != nil {
		summary.ChartType = recommendation.Chosen.ChartType
		summary.ChartName = recommendation.Chosen.Name
	}
	return summary
}

func cloneRecommendation(recommendation *domain.Recommendation) *domain.Recommendation {
	data, _ := json.Marshal(recommendation)
	var cloned domain.Recommendation
	_ = json.Unmarshal(data, &cloned)
	return &cloned
}

func cloneLock(lock *domain.Lock) *domain.Lock {
	data, _ := json.Marshal(lock)
	var cloned domain.Lock
	_ = json.Unmarshal(data, &cloned)
	return &cloned
}

func appendEvent(state *store.State, event domain.Event) {
	state.Events = append(state.Events, event)
	if len(state.Events) > 300 {
		state.Events = state.Events[len(state.Events)-300:]
	}
}

func latestLogical(state *store.State, logicalKey string) *domain.Recommendation {
	var latest *domain.Recommendation
	for _, recommendation := range state.Recommendations {
		if recommendation.Context.LogicalKey() != logicalKey {
			continue
		}
		if latest == nil || recommendation.CreatedAt.After(latest.CreatedAt) {
			latest = recommendation
		}
	}
	return latest
}

func normalizeLevels(levels []string) ([]string, error) {
	cleaned := make([]string, 0, len(levels))
	for _, level := range levels {
		level = strings.TrimSpace(level)
		if level == "" {
			return nil, errorf(http.StatusBadRequest, "invalid_levels", "层级不能为空")
		}
		cleaned = append(cleaned, level)
	}
	if len(cleaned) == 0 {
		return nil, errorf(http.StatusBadRequest, "invalid_levels", "至少需要保留一个层级")
	}
	return cleaned, nil
}
