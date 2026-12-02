package engine

import (
	"fmt"
	"sort"
	"strings"

	"chartadvisor/internal/catalog"
	"chartadvisor/internal/domain"
)

type Policy struct {
	MinRecommendationSamples int
	MaxPreviewGroups         int
}

type Result struct {
	Outcome     string
	Chosen      *domain.ChartChoice
	Score       int
	SampleSize  int
	GroupCount  int
	Evaluations []domain.Evaluation
	Explanation domain.Explanation
	Preview     *domain.Preview
}

type Engine struct {
	Catalog *catalog.Mock
}

func New(catalogMock *catalog.Mock) *Engine {
	return &Engine{Catalog: catalogMock}
}

func (e *Engine) Evaluate(dataset *domain.Dataset, dim domain.Dimension, goal domain.Goal, measure domain.Measure, agg domain.Aggregation, level string, policy Policy) Result {
	labelIndex := indexOf(dim.Levels, level)
	if labelIndex < 0 {
		return Result{Outcome: "no_candidate", Explanation: domain.Explanation{
			Verdict: "所选层级不属于当前维度，无法生成建议。",
		}}
	}
	sampleSize, groups := collectGroups(dataset, dim.ID, labelIndex, measure.ID, agg.ID)
	groupCount := len(groups)
	candidates := e.Catalog.List()
	evaluations := make([]domain.Evaluation, 0, len(candidates))
	bestChart := ""
	bestScore := -1
	for _, candidate := range candidates {
		evaluation := evaluateCandidate(dataset, dim, goal, measure, agg, level, candidate, sampleSize, groupCount, policy)
		evaluations = append(evaluations, evaluation)
		if evaluation.Applicable && (bestScore < 0 || evaluation.Score > bestScore || (evaluation.Score == bestScore && evaluation.ChartType < bestChart)) {
			bestChart = evaluation.ChartType
			bestScore = evaluation.Score
		}
	}
	sortEvaluations(evaluations)
	best := -1
	if bestChart != "" {
		for i := range evaluations {
			if evaluations[i].ChartType == bestChart {
				best = i
				break
			}
		}
	}
	result := Result{SampleSize: sampleSize, GroupCount: groupCount, Evaluations: evaluations}
	switch {
	case sampleSize < policy.MinRecommendationSamples:
		result.Outcome = "insufficient_samples"
		result.Explanation = buildExplanation(dim, goal, measure, agg, level, sampleSize, groupCount, evaluations, best, policy, result.Outcome)
	case best < 0:
		result.Outcome = "no_candidate"
		result.Explanation = buildExplanation(dim, goal, measure, agg, level, sampleSize, groupCount, evaluations, best, policy, result.Outcome)
	default:
		result.Outcome = "recommended"
		chosen := evaluations[best]
		chart, _ := e.Catalog.ByType(chosen.ChartType)
		result.Chosen = &domain.ChartChoice{
			ChartType: chart.ChartType, Name: chart.Name,
			Conditions: append([]string(nil), chart.Conditions...),
			Rationale:  chart.Why,
		}
		result.Score = chosen.Score
		result.Preview = buildPreview(chart.ChartType, dataset, dim, measure, agg, labelIndex, groups, sampleSize, policy.MaxPreviewGroups)
		result.Explanation = buildExplanation(dim, goal, measure, agg, level, sampleSize, groupCount, evaluations, best, policy, result.Outcome)
	}
	return result
}

func evaluateCandidate(dataset *domain.Dataset, dim domain.Dimension, goal domain.Goal, measure domain.Measure, agg domain.Aggregation, level string, candidate catalog.Candidate, sampleSize, groupCount int, policy Policy) domain.Evaluation {
	evaluation := domain.Evaluation{
		ChartType: candidate.ChartType, Name: candidate.Name,
		SampleSize: sampleSize, GroupCount: groupCount,
	}
	addBlocker := func(blocker string) { evaluation.Blockers = append(evaluation.Blockers, blocker) }
	addReason := func(reason string) { evaluation.Reasons = append(evaluation.Reasons, reason) }

	if sampleSize < policy.MinRecommendationSamples {
		addBlocker(fmt.Sprintf("推荐最低样本 %d 条，当前 %d 条", policy.MinRecommendationSamples, sampleSize))
	}
	if !contains(candidate.Goals, goal.ID) {
		addBlocker(fmt.Sprintf("候选适用目标不含“%s”", goal.Name))
	} else {
		addReason(fmt.Sprintf("分析目标“%s”在候选适用范围内", goal.Name))
	}
	if !contains(candidate.DimensionKinds, "any") && !contains(candidate.DimensionKinds, dim.Kind) {
		kind := "类别型"
		if dim.Kind == "time" {
			kind = "时间型"
		}
		addBlocker(fmt.Sprintf("候选要求 %s 维度，当前“%s”为%s维度", strings.Join(candidate.DimensionKinds, "/"), dim.Name, kind))
	} else {
		addReason(fmt.Sprintf("“%s”维度类型满足候选要求", dim.Name))
	}
	if !contains(candidate.Aggregations, agg.ID) {
		addBlocker(fmt.Sprintf("候选不支持“%s”聚合", agg.Name))
	} else {
		addReason(fmt.Sprintf("聚合方式“%s”在候选支持范围内", agg.Name))
	}
	if !contains(measure.Aggregations, agg.ID) {
		addBlocker(fmt.Sprintf("指标“%s”不支持“%s”聚合", measure.Name, agg.Name))
	}
	numericMeasures := 0
	for _, m := range dataset.Measures {
		if m.Kind == "numeric" {
			numericMeasures++
		}
	}
	if numericMeasures < candidate.MinNumericMeasures {
		addBlocker(fmt.Sprintf("候选至少需要 %d 个数值指标，当前 %d 个", candidate.MinNumericMeasures, numericMeasures))
	}
	if sampleSize < candidate.MinSamples {
		addBlocker(fmt.Sprintf("候选最低样本 %d 条，当前 %d 条", candidate.MinSamples, sampleSize))
	} else {
		addReason(fmt.Sprintf("样本 %d 条达到候选最低 %d 条", sampleSize, candidate.MinSamples))
	}
	if groupCount < candidate.MinGroups {
		addBlocker(fmt.Sprintf("当前 %d 个分组，低于候选最低 %d 个", groupCount, candidate.MinGroups))
	} else {
		addReason(fmt.Sprintf("%d 个分组满足最低 %d 个", groupCount, candidate.MinGroups))
	}
	if candidate.MaxGroups > 0 && groupCount > candidate.MaxGroups {
		addBlocker(fmt.Sprintf("当前 %d 个分组，超过候选上限 %d 个", groupCount, candidate.MaxGroups))
	} else if candidate.MaxGroups > 0 {
		addReason(fmt.Sprintf("%d 个分组未超过上限 %d 个", groupCount, candidate.MaxGroups))
	}
	evaluation.Applicable = len(evaluation.Blockers) == 0
	if evaluation.Applicable {
		evaluation.Score = scoreCandidate(candidate, groupCount, sampleSize, agg.ID)
	} else {
		evaluation.Score = 0
	}
	return evaluation
}

func scoreCandidate(candidate catalog.Candidate, groupCount, sampleSize int, aggregation string) int {
	score := candidate.BaseScore
	if contains(candidate.BestAggregations, aggregation) {
		score += 5
	}
	if sampleSize >= candidate.MinSamples*2 {
		score += 2
	}
	if candidate.MaxGroups > 0 && groupCount <= maxInt(1, candidate.MaxGroups/2) {
		score += 3
	}
	return minInt(100, score)
}

func buildExplanation(dim domain.Dimension, goal domain.Goal, measure domain.Measure, agg domain.Aggregation, level string, sampleSize, groupCount int, evaluations []domain.Evaluation, best int, policy Policy, outcome string) domain.Explanation {
	kind := "类别型"
	if dim.Kind == "time" {
		kind = "时间型"
	}
	dimension := domain.Factor{
		Title: "数据维度",
		Detail: fmt.Sprintf("在“%s · %s”层级形成 %d 个分组、%d 条有效样本；%s维度决定图型能否表达顺序或类别差异。",
			dim.Name, level, groupCount, sampleSize, kind),
	}
	goalDetail := fmt.Sprintf("分析目标“%s”：%s", goal.Name, goal.Description)
	if best >= 0 {
		goalDetail += fmt.Sprintf(" 目录中“%s”的匹配优先级为 %d，满足目标约束。", evaluations[best].Name, evaluations[best].Score)
	} else {
		goalDetail += " 当前没有候选同时满足全部目标与维度约束。"
	}
	aggregation := domain.Factor{
		Title:  "聚合方式",
		Detail: fmt.Sprintf("按“%s”聚合“%s”：%s", agg.Name, measure.Name, agg.Description),
	}
	sampleDetail := fmt.Sprintf("有效样本 %d 条，推荐最低门槛 %d 条；当前层级 %d 个分组。", sampleSize, policy.MinRecommendationSamples, groupCount)
	if sampleSize < policy.MinRecommendationSamples {
		sampleDetail += " 样本规模不足，不强制给出推荐。"
	}
	verdict := ""
	switch outcome {
	case "recommended":
		verdict = fmt.Sprintf("选择“%s”：维度层级、分析目标、聚合方式和样本规模均满足目录条件。", evaluations[best].Name)
	case "insufficient_samples":
		verdict = fmt.Sprintf("样本规模不足（%d 条 < 最低 %d 条），不给出强制推荐；补充样本后再生成建议。", sampleSize, policy.MinRecommendationSamples)
	default:
		reasons := closestBlockers(evaluations)
		verdict = fmt.Sprintf("在“%s · %s”层级没有同时满足条件的候选：%s。可调整层级、聚合方式或分析目标。",
			dim.Name, level, reasons)
	}
	return domain.Explanation{
		Dimension: dimension, Goal: domain.Factor{Title: "分析目标", Detail: goalDetail},
		Aggregation: aggregation, Sample: domain.Factor{Title: "样本与分组", Detail: sampleDetail},
		Verdict: verdict,
	}
}

func closestBlockers(evaluations []domain.Evaluation) string {
	var parts []string
	for _, evaluation := range evaluations {
		if len(evaluation.Blockers) == 0 {
			continue
		}
		parts = append(parts, evaluation.Name+"："+strings.Join(evaluation.Blockers, "；"))
		if len(parts) == 3 {
			break
		}
	}
	if len(parts) == 0 {
		return "候选均不适用"
	}
	return strings.Join(parts, " / ")
}

func sortEvaluations(evaluations []domain.Evaluation) {
	sort.SliceStable(evaluations, func(i, j int) bool {
		if evaluations[i].Applicable != evaluations[j].Applicable {
			return evaluations[i].Applicable
		}
		if evaluations[i].Score != evaluations[j].Score {
			return evaluations[i].Score > evaluations[j].Score
		}
		return evaluations[i].ChartType < evaluations[j].ChartType
	})
}

func indexOf(values []string, target string) int {
	for i, value := range values {
		if value == target {
			return i
		}
	}
	return -1
}

func contains(values []string, target string) bool {
	return indexOf(values, target) >= 0
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
