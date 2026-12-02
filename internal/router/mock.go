package router

import (
	"fmt"
	"hash/fnv"
	"math/rand"
	"strings"
)

const localMockNotice = "本地 Mock · 未访问真实供应商"

type mockResult struct {
	LatencyMS    int
	InputTokens  int
	OutputTokens int
	Response     string
	FinishReason string
	Error        string
}

func localMockResponse(model Model, task Task, request RouteRequest, attemptIndex int, forceFailure bool) mockResult {
	base := int(float64(model.LatencyMS) * model.Health.LatencyFactor)
	seed := mockSeed(model.ID, task.ID, request, attemptIndex)
	rng := rand.New(rand.NewSource(seed))
	jitter := 0
	if base > 0 {
		jitter = rng.Intn(base/5 + 1)
	}
	result := mockResult{
		LatencyMS:    base + jitter,
		InputTokens:  request.ContextTokens,
		OutputTokens: task.OutputTokens + rng.Intn(101) - 50,
		FinishReason: "stop",
	}
	if forceFailure {
		result.LatencyMS = 410 + rng.Intn(180)
		result.OutputTokens = 0
		result.Response = ""
		result.FinishReason = "error"
		result.Error = "上游返回 529：容量不足（本地 mock 故障注入）"
		return result
	}
	result.Response = mockCopy(model, task, request)
	return result
}

func mockSeed(modelID, taskID string, request RouteRequest, attemptIndex int) int64 {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s|%s|%d|%.4f|%t|%d", modelID, taskID, request.ContextTokens, request.CostCap, request.SimulateFailure, attemptIndex)
	// #nosec G115 -- converting a 64-bit hash to a seeded PRNG is intentional.
	return int64(h.Sum64())
}

func mockCopy(model Model, task Task, request RouteRequest) string {
	prefix := fmt.Sprintf("[%s / %s]", model.Name, localMockNotice)
	switch task.ID {
	case "code":
		return prefix + "\n" +
			"建议先补一个输入校验层，再执行迁移。关键步骤：\n" +
			"1. 为路由配置增加 schema 校验与默认值；\n" +
			"2. 用表驱动测试覆盖边界上下文与零预算；\n" +
			"3. 将降级失败写入结构化日志，保留 policy_version。\n" +
			"我可以继续生成 Go 1.24 实现与测试。"
	case "reasoning":
		return prefix + "\n" +
			"结论：采用“硬约束筛选 + 加权排序”的两阶段模型。\n" +
			"· 硬约束负责上下文、预算与不可用供应商；\n" +
			"· 加权排序同时观察质量、成本、延迟和健康度；\n" +
			"· 降级链保持排序不变，仅在前序模型失败时前移。\n" +
			"风险主要来自健康度快速变化，因此每次请求都应重新快照供应商状态。"
	case "extraction":
		return prefix + "\n" +
			"{\n" +
			"  \"intent\": \"model_route\",\n" +
			"  \"context_tokens\": " + fmt.Sprintf("%d", request.ContextTokens) + ",\n" +
			"  \"cost_cap_usd\": " + fmt.Sprintf("%.4f", request.CostCap) + ",\n" +
			"  \"fields\": [\"task_type\", \"quality\", \"cost\", \"latency\", \"health\"],\n" +
			"  \"confidence\": 0.94\n" +
			"}"
	case "creative":
		return prefix + "\n" +
			"把路由决策写成一条可追溯的航线：质量是目的地，成本是燃油，延迟是风，健康度是天气。\n" +
			"每次请求起飞前，系统都重新读取四块仪表；主模型先飞，降级链是按综合得分排好的备降机场。\n" +
			"版本切换只换航海图，不擦除塔台日志，因此每次改道都有据可查。"
	default:
		text := strings.TrimSpace(fmt.Sprintf(
			"%s\n这是来自 %s 的本地模拟回答。针对当前 %d token 上下文，我建议先明确目标与约束，再按最小可验证步骤执行。",
			prefix, model.Name, request.ContextTokens))
		return text
	}
}
