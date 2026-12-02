package router

import "time"

var Tasks = []Task{
	{ID: "code", Name: "代码生成", Description: "实现、修复与解释代码", OutputTokens: 900, Accent: "#2dd4bf"},
	{ID: "reasoning", Name: "复杂推理", Description: "多步骤分析与规划", OutputTokens: 1200, Accent: "#a78bfa"},
	{ID: "extraction", Name: "结构化抽取", Description: "实体、字段与 JSON 抽取", OutputTokens: 600, Accent: "#f59e0b"},
	{ID: "creative", Name: "内容创作", Description: "文案、叙事与创意延展", OutputTokens: 1000, Accent: "#fb7185"},
	{ID: "chat", Name: "通用问答", Description: "日常对话与知识检索", OutputTokens: 500, Accent: "#38bdf8"},
}

var Models = []Model{
	{
		ID: "nimbus-pro", Name: "Nimbus Pro", Vendor: "Nimbus Labs", Color: "#60a5fa",
		Quality: 96, TaskQuality: map[string]float64{"code": 96, "reasoning": 97, "extraction": 90, "creative": 95, "chat": 92},
		LatencyMS: 920, InputCost: 5.00, OutputCost: 15.00, MaxContext: 131072,
		Supports: []string{"code", "reasoning", "extraction", "creative", "chat"},
		Health:   Health{Status: "healthy", Score: 98, SuccessRate: 0.995, LatencyFactor: 1.0},
		Summary:  "旗舰级全能模型，复杂任务质量领先，单位成本较高。",
	},
	{
		ID: "athena-sonnet", Name: "Athena Sonnet", Vendor: "Athena AI", Color: "#a78bfa",
		Quality: 92, TaskQuality: map[string]float64{"code": 94, "reasoning": 92, "extraction": 91, "creative": 93, "chat": 90},
		LatencyMS: 610, InputCost: 3.00, OutputCost: 9.00, MaxContext: 200000,
		Supports: []string{"code", "reasoning", "extraction", "creative", "chat"},
		Health:   Health{Status: "healthy", Score: 96, SuccessRate: 0.988, LatencyFactor: 1.0},
		Summary:  "质量与延迟均衡，适合作为大多数生产任务的首选。",
	},
	{
		ID: "drift-v3", Name: "Drift V3", Vendor: "Driftworks", Color: "#f472b6",
		Quality: 89, TaskQuality: map[string]float64{"code": 90, "reasoning": 91, "extraction": 86, "creative": 84, "chat": 82},
		LatencyMS: 740, InputCost: 0.40, OutputCost: 1.00, MaxContext: 262144,
		Supports: []string{"code", "reasoning", "extraction"},
		Health:   Health{Status: "degraded", Score: 67, SuccessRate: 0.832, LatencyFactor: 1.35},
		Summary:  "高上下文性价比模型，供应商当前健康度波动。",
	},
	{
		ID: "pulse-flash", Name: "Pulse Flash", Vendor: "Pulse Cloud", Color: "#fbbf24",
		Quality: 79, TaskQuality: map[string]float64{"code": 77, "reasoning": 74, "extraction": 82, "creative": 78, "chat": 83},
		LatencyMS: 230, InputCost: 0.35, OutputCost: 1.20, MaxContext: 1000000,
		Supports: []string{"code", "extraction", "creative", "chat"},
		Health:   Health{Status: "healthy", Score: 94, SuccessRate: 0.991, LatencyFactor: 1.0},
		Summary:  "低延迟、长上下文，适合大批量和高吞吐请求。",
	},
	{
		ID: "quanta-mini", Name: "Quanta Mini", Vendor: "Quanta Compute", Color: "#34d399",
		Quality: 71, TaskQuality: map[string]float64{"code": 70, "reasoning": 66, "extraction": 78, "creative": 68, "chat": 76},
		LatencyMS: 155, InputCost: 0.18, OutputCost: 0.70, MaxContext: 131072,
		Supports: []string{"code", "extraction", "chat"},
		Health:   Health{Status: "healthy", Score: 99, SuccessRate: 0.997, LatencyFactor: 1.0},
		Summary:  "成本最低、响应最快，适合简单抽取与分类。",
	},
	{
		ID: "terra-70b", Name: "Terra 70B", Vendor: "Terra Studio", Color: "#fb923c",
		Quality: 83, TaskQuality: map[string]float64{"code": 84, "reasoning": 85, "extraction": 80, "creative": 76, "chat": 74},
		LatencyMS: 490, InputCost: 0.60, OutputCost: 1.80, MaxContext: 65536,
		Supports: []string{"code", "reasoning", "extraction"},
		Health:   Health{Status: "degraded", Score: 72, SuccessRate: 0.876, LatencyFactor: 1.25},
		Summary:  "开源部署模型，成本适中，近期延迟略有抖动。",
	},
	{
		ID: "ember-lite", Name: "Ember Lite", Vendor: "Ember Systems", Color: "#94a3b8",
		Quality: 64, TaskQuality: map[string]float64{"code": 58, "reasoning": 55, "extraction": 73, "creative": 66, "chat": 72},
		LatencyMS: 125, InputCost: 0.10, OutputCost: 0.35, MaxContext: 32768,
		Supports: []string{"code", "extraction", "creative", "chat"},
		Health:   Health{Status: "down", Score: 0, SuccessRate: 0.0, LatencyFactor: 0.0},
		Summary:  "极低成本小模型，当前供应商不可用，暂不参与路由。",
	},
}

var DefaultPolicies = []Policy{
	{
		ID: "v1", Name: "平衡基线", Tagline: "四因子等权演进版",
		Description: "以健康度为底座，在质量、成本与延迟之间保持稳定平衡。",
		CreatedAt:   timeDate(2026, 11, 28), FallbackDepth: 3,
		TaskWeights: map[string]Weights{
			"code":       {Quality: 0.42, Cost: 0.18, Latency: 0.24, Health: 0.16},
			"reasoning":  {Quality: 0.50, Cost: 0.14, Latency: 0.20, Health: 0.16},
			"extraction": {Quality: 0.30, Cost: 0.30, Latency: 0.20, Health: 0.20},
			"creative":   {Quality: 0.46, Cost: 0.16, Latency: 0.22, Health: 0.16},
			"chat":       {Quality: 0.34, Cost: 0.25, Latency: 0.23, Health: 0.18},
		},
	},
	{
		ID: "v2", Name: "质量优先", Tagline: "降低故障与返工风险",
		Description: "提高任务质量和供应商健康权重，复杂请求优先走旗舰模型。",
		CreatedAt:   timeDate(2026, 12, 1), FallbackDepth: 4,
		TaskWeights: map[string]Weights{
			"code":       {Quality: 0.66, Cost: 0.06, Latency: 0.13, Health: 0.15},
			"reasoning":  {Quality: 0.72, Cost: 0.04, Latency: 0.08, Health: 0.16},
			"extraction": {Quality: 0.55, Cost: 0.15, Latency: 0.12, Health: 0.18},
			"creative":   {Quality: 0.68, Cost: 0.06, Latency: 0.10, Health: 0.16},
			"chat":       {Quality: 0.58, Cost: 0.10, Latency: 0.12, Health: 0.20},
		},
	},
	{
		ID: "v3", Name: "成本优先", Tagline: "高并发预算模式",
		Description: "把预算与延迟放在首位，同时保留健康度硬性淘汰。",
		CreatedAt:   timeDate(2026, 12, 3), FallbackDepth: 2,
		TaskWeights: map[string]Weights{
			"code":       {Quality: 0.32, Cost: 0.30, Latency: 0.23, Health: 0.15},
			"reasoning":  {Quality: 0.38, Cost: 0.24, Latency: 0.22, Health: 0.16},
			"extraction": {Quality: 0.22, Cost: 0.40, Latency: 0.20, Health: 0.18},
			"creative":   {Quality: 0.34, Cost: 0.30, Latency: 0.22, Health: 0.14},
			"chat":       {Quality: 0.24, Cost: 0.38, Latency: 0.22, Health: 0.16},
		},
	},
}

func timeDate(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func ModelByID(id string) (Model, bool) {
	for _, model := range Models {
		if model.ID == id {
			return model, true
		}
	}
	return Model{}, false
}

func TaskByID(id string) (Task, bool) {
	for _, task := range Tasks {
		if task.ID == id {
			return task, true
		}
	}
	return Task{}, false
}
