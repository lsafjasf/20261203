package router

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

type Engine struct {
	store *Store
}

func NewEngine(store *Store) *Engine {
	return &Engine{store: store}
}

func (e *Engine) Route(request RouteRequest) (Decision, error) {
	if request.TaskType == "" {
		request.TaskType = "chat"
	}
	if _, ok := TaskByID(request.TaskType); !ok {
		return Decision{}, fmt.Errorf("unknown task type %q", request.TaskType)
	}
	if request.ContextTokens < 1 || request.ContextTokens > 2000000 {
		return Decision{}, fmt.Errorf("context_tokens must be between 1 and 2,000,000")
	}
	if request.CostCap <= 0 {
		return Decision{}, fmt.Errorf("cost_cap must be greater than zero")
	}

	policy := e.store.ActivePolicy()
	task, _ := TaskByID(request.TaskType)
	weights, ok := policy.TaskWeights[request.TaskType]
	if !ok {
		return Decision{}, fmt.Errorf("policy %s has no weights for task %s", policy.ID, request.TaskType)
	}
	candidates := scoreCandidates(Models, task, request, weights)

	decision := Decision{
		ID:            newDecisionID(),
		CreatedAt:     time.Now().UTC(),
		Status:        "routed",
		PolicyVersion: policy.ID,
		PolicyName:    policy.Name,
		Weights:       weights,
		Request:       request,
		Candidates:    candidates,
		FallbackChain: []string{},
		FallbackNames: []string{},
		Reasons:       []string{},
		Attempts:      []Attempt{},
	}

	eligible := eligibleCandidates(candidates)
	if len(eligible) == 0 {
		decision.Status = "unroutable"
		decision.Summary = "没有模型同时满足上下文、预算和健康度约束，请放宽预算或缩短上下文。"
		decision.Reasons = buildUnroutableReasons(candidates)
		if err := e.store.AppendDecision(decision); err != nil {
			return Decision{}, err
		}
		return decision, nil
	}

	primary := eligible[0]
	depth := policy.FallbackDepth
	if depth < 0 {
		depth = 0
	}
	maxFallbacks := len(eligible) - 1
	if depth < maxFallbacks {
		maxFallbacks = depth
	}
	decision.Primary = primary.ModelID
	decision.PrimaryName = primary.Name
	decision.EstimatedCost = primary.EstimatedCost
	decision.Reasons = buildReasons(task, weights, primary, eligible, candidates, request)
	for i := 1; i <= maxFallbacks; i++ {
		decision.FallbackChain = append(decision.FallbackChain, eligible[i].ModelID)
		decision.FallbackNames = append(decision.FallbackNames, eligible[i].Name)
	}

	attemptModels := append([]CandidateScore{primary}, eligible[1:maxFallbacks+1]...)
	for index, candidate := range attemptModels {
		model, _ := ModelByID(candidate.ModelID)
		forceFailure := request.SimulateFailure && index == 0
		result := localMockResponse(model, task, request, index, forceFailure)
		attempt := Attempt{
			ModelID:      model.ID,
			ModelName:    model.Name,
			Status:       "success",
			LatencyMS:    result.LatencyMS,
			InputTokens:  result.InputTokens,
			OutputTokens: result.OutputTokens,
			Response:     result.Response,
			FinishReason: result.FinishReason,
			Error:        result.Error,
		}
		if result.Error != "" {
			attempt.Status = "failed"
		}
		decision.Attempts = append(decision.Attempts, attempt)
		if attempt.Status == "success" {
			decision.Selected = model.ID
			decision.SelectedName = model.Name
			decision.FallbackUsed = index > 0
			decision.ActualCost = actualCost(model, result.InputTokens, result.OutputTokens)
			break
		}
	}

	if decision.Selected == "" {
		decision.Status = "failed"
		decision.Summary = "主模型与降级链均调用失败，本地 mock 已记录每一次尝试。"
	} else if decision.FallbackUsed {
		decision.Summary = fmt.Sprintf("主模型 %s 失败，已切换至降级链中的 %s。", decision.PrimaryName, decision.SelectedName)
		firstError := "调用失败"
		if len(decision.Attempts) > 0 && decision.Attempts[0].Error != "" {
			firstError = decision.Attempts[0].Error
		}
		decision.Reasons = append(decision.Reasons, fmt.Sprintf(
			"首选 %s 返回失败（%s），系统按降级顺序重试，由 %s 在第 %d 次调用中成功接管。",
			decision.PrimaryName, firstError, decision.SelectedName, len(decision.Attempts),
		))
	} else {
		decision.Summary = fmt.Sprintf("按综合得分选择 %s，并为后续故障准备了 %d 个降级候选。", decision.PrimaryName, len(decision.FallbackChain))
	}

	if err := e.store.AppendDecision(decision); err != nil {
		return Decision{}, err
	}
	return decision, nil
}

func scoreCandidates(models []Model, task Task, request RouteRequest, weights Weights) []CandidateScore {
	scores := make([]CandidateScore, 0, len(models))
	for _, model := range models {
		estimated := estimateCost(model, request.ContextTokens, task.OutputTokens)
		effectiveLatency := float64(model.LatencyMS) * model.Health.LatencyFactor
		candidate := CandidateScore{
			ModelID:       model.ID,
			Name:          model.Name,
			Vendor:        model.Vendor,
			Color:         model.Color,
			QualityRaw:    model.QualityFor(task.ID),
			CostRaw:       estimated,
			EstimatedCost: estimated,
			LatencyRaw:    effectiveLatency,
			HealthRaw:     model.Health.Score,
			HealthStatus:  model.Health.Status,
		}
		if !model.SupportsTask(task.ID) {
			candidate.RejectionReasons = append(candidate.RejectionReasons, "不支持该任务类型")
		}
		if request.ContextTokens > model.MaxContext {
			candidate.RejectionReasons = append(candidate.RejectionReasons, fmt.Sprintf("上下文上限为 %d tokens", model.MaxContext))
		}
		if estimated > request.CostCap {
			candidate.RejectionReasons = append(candidate.RejectionReasons, fmt.Sprintf("估算成本 $%.4f 超出上限", estimated))
		}
		if model.Health.Status == "down" {
			candidate.RejectionReasons = append(candidate.RejectionReasons, "供应商当前不可用")
		}
		candidate.Eligible = len(candidate.RejectionReasons) == 0
		scores = append(scores, candidate)
	}

	minCost := math.MaxFloat64
	minLatency := math.MaxFloat64
	for _, candidate := range scores {
		if !candidate.Eligible {
			continue
		}
		if candidate.CostRaw < minCost {
			minCost = candidate.CostRaw
		}
		if candidate.LatencyRaw < minLatency {
			minLatency = candidate.LatencyRaw
		}
	}
	for i := range scores {
		candidate := &scores[i]
		if !candidate.Eligible {
			continue
		}
		candidate.QualityScore = clamp(candidate.QualityRaw/100, 0, 1)
		candidate.CostScore = clamp(minCost/candidate.CostRaw, 0, 1)
		candidate.LatencyScore = clamp(minLatency/candidate.LatencyRaw, 0, 1)
		candidate.HealthScore = clamp(candidate.HealthRaw/100, 0, 1)
		candidate.TotalScore = 100 * (weights.Quality*candidate.QualityScore +
			weights.Cost*candidate.CostScore +
			weights.Latency*candidate.LatencyScore +
			weights.Health*candidate.HealthScore)
	}
	sort.SliceStable(scores, func(i, j int) bool {
		if scores[i].Eligible != scores[j].Eligible {
			return scores[i].Eligible
		}
		if scores[i].Eligible && scores[i].TotalScore != scores[j].TotalScore {
			return scores[i].TotalScore > scores[j].TotalScore
		}
		return scores[i].Name < scores[j].Name
	})
	for i := range scores {
		if scores[i].Eligible {
			scores[i].Rank = i + 1
		}
	}
	return scores
}

func eligibleCandidates(candidates []CandidateScore) []CandidateScore {
	result := make([]CandidateScore, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Eligible {
			result = append(result, candidate)
		}
	}
	return result
}

func estimateCost(model Model, inputTokens, outputTokens int) float64 {
	return float64(inputTokens)/1_000_000*model.InputCost +
		float64(outputTokens)/1_000_000*model.OutputCost
}

func actualCost(model Model, inputTokens, outputTokens int) float64 {
	return estimateCost(model, inputTokens, outputTokens)
}

func buildReasons(task Task, weights Weights, primary CandidateScore, eligible []CandidateScore, all []CandidateScore, request RouteRequest) []string {
	reasons := []string{
		fmt.Sprintf("「%s」任务权重：质量 %.0f%% / 成本 %.0f%% / 延迟 %.0f%% / 健康度 %.0f%%。",
			task.Name, weights.Quality*100, weights.Cost*100, weights.Latency*100, weights.Health*100),
		fmt.Sprintf("%s 的任务质量分 %.1f，满足 %d token 上下文，估算成本 $%.4f（预算 $%.2f）。",
			primary.Name, primary.QualityRaw, request.ContextTokens, primary.EstimatedCost, request.CostCap),
		fmt.Sprintf("供应商健康度 %.0f（%s），健康因子得分 %.2f；按健康状态修正后的延迟为 %.0fms。",
			primary.HealthRaw, healthLabel(primary.HealthStatus), primary.HealthScore, primary.LatencyRaw),
	}
	if len(eligible) > 1 {
		margin := primary.TotalScore - eligible[1].TotalScore
		reasons = append(reasons, fmt.Sprintf("四因子综合得分 %.1f，领先次选 %s %.1f 分；降级链按同一排序向后截取。",
			primary.TotalScore, eligible[1].Name, margin))
	} else {
		reasons = append(reasons, fmt.Sprintf("四因子综合得分 %.1f；本次仅有一个模型通过硬约束，降级链为空。", primary.TotalScore))
	}
	down := 0
	for _, candidate := range all {
		if candidate.HealthStatus == "down" {
			down++
		}
	}
	if down > 0 {
		reasons = append(reasons, fmt.Sprintf("健康度硬约束已排除 %d 个不可用供应商，未参与质量与价格比较。", down))
	}
	return reasons
}

func buildUnroutableReasons(candidates []CandidateScore) []string {
	if len(candidates) == 0 {
		return []string{"候选池为空，无法路由。"}
	}
	reasons := []string{"所有候选均未通过硬约束，因此没有生成降级链。"}
	for _, candidate := range candidates {
		if len(candidate.RejectionReasons) > 0 {
			reasons = append(reasons, fmt.Sprintf("%s：%s。", candidate.Name, strings.Join(candidate.RejectionReasons, "；")))
		}
	}
	return reasons
}

func healthLabel(status string) string {
	switch status {
	case "healthy":
		return "健康"
	case "degraded":
		return "降级"
	case "down":
		return "不可用"
	default:
		return status
	}
}

func clamp(value, low, high float64) float64 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func newDecisionID() string {
	random := make([]byte, 3)
	if _, err := rand.Read(random); err != nil {
		return "dec-" + time.Now().UTC().Format("20060102-150405.000000")
	}
	return "dec-" + time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(random)
}

func CompareDecisions(left, right Decision) Comparison {
	comparison := Comparison{
		Left:          left,
		Right:         right,
		AddedModels:   []string{},
		RemovedModels: []string{},
		SharedModels:  []string{},
	}
	comparison.PrimaryChanged = left.Primary != right.Primary
	comparison.ChainChanged = !sameStrings(left.FallbackChain, right.FallbackChain)
	leftSet := chainSet(left)
	rightSet := chainSet(right)
	for id, name := range rightSet {
		if _, ok := leftSet[id]; !ok {
			comparison.AddedModels = append(comparison.AddedModels, name)
		}
	}
	for id, name := range leftSet {
		if _, ok := rightSet[id]; !ok {
			comparison.RemovedModels = append(comparison.RemovedModels, name)
		}
	}
	for id, name := range leftSet {
		if _, ok := rightSet[id]; ok {
			comparison.SharedModels = append(comparison.SharedModels, name)
		}
	}
	sort.Strings(comparison.AddedModels)
	sort.Strings(comparison.RemovedModels)
	sort.Strings(comparison.SharedModels)

	switch {
	case comparison.PrimaryChanged && comparison.ChainChanged:
		comparison.Summary = fmt.Sprintf("主模型由 %s 变为 %s，降级链同步调整。", left.PrimaryName, right.PrimaryName)
	case comparison.PrimaryChanged:
		comparison.Summary = fmt.Sprintf("主模型由 %s 变为 %s，降级链成员保持一致。", left.PrimaryName, right.PrimaryName)
	case comparison.ChainChanged:
		comparison.Summary = "主模型未变，但降级链顺序或成员发生变化。"
	default:
		comparison.Summary = "两次请求的主模型与降级链完全一致。"
	}
	return comparison
}

func chainSet(decision Decision) map[string]string {
	set := make(map[string]string)
	if decision.Primary != "" {
		set[decision.Primary] = decision.PrimaryName
	}
	for i, id := range decision.FallbackChain {
		name := id
		if i < len(decision.FallbackNames) {
			name = decision.FallbackNames[i]
		}
		set[id] = name
	}
	return set
}

func sameStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
