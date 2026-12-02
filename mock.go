package main

// mockInsight 本地 mock：按校验结果返回风险说明与后续建议，不访问外部服务。
func mockInsight(rep ValidationReport, m MetricResult) MockInsight {
	ins := MockInsight{}
	if !rep.Randomized {
		ins.Risks = append(ins.Risks, "分流非随机，组间差异可能来自用户自选择而非实验策略")
		ins.Suggestions = append(ins.Suggestions, "重新以随机分流方式运行实验后再下结论")
	}
	if !rep.SampleSufficient {
		ins.Risks = append(ins.Risks, "样本量不足，统计功效低，结论只能标记为低置信")
		ins.Suggestions = append(ins.Suggestions, "延长实验周期或扩大流量比例，达到最低样本量后复测")
	}
	if len(rep.DefinitionChanges) > 0 {
		ins.Risks = append(ins.Risks, "指标口径在实验期间发生变化，趋势对比可能失真")
		ins.Suggestions = append(ins.Suggestions, "按新口径重算历史基线，或仅比较口径一致的时间窗口")
	}
	if m.PValue >= 0.05 {
		ins.Risks = append(ins.Risks, "差异未达到统计显著（p≥0.05），可能是随机波动")
		ins.Suggestions = append(ins.Suggestions, "累积更多数据后重新检验，避免过早全量发布")
	}
	if len(ins.Risks) == 0 {
		ins.Risks = append(ins.Risks, "未发现显著风险，仍建议关注长期效应与新奇效应衰减")
		ins.Suggestions = append(ins.Suggestions, "按灰度节奏逐步放量，并持续监控护栏指标")
	}
	return ins
}
