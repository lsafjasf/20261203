package main

import "sort"

var localNotificationTemplates = []NotificationTemplate{
	{
		ID:       "nt-sev1",
		Severity: SeveritySEV1,
		Channel:  "值班群 + 电话",
		Subject:  "[SEV1] {{incident}} 正在处置",
		Body:     "已拉起 SEV1 应急响应，总指挥与各业务负责人请进入作战室。{{incident}} 的影响、处置动作和下一次更新时间将同步在本群。",
	},
	{
		ID:       "nt-sev2",
		Severity: SeveritySEV2,
		Channel:  "值班群",
		Subject:  "[SEV2] {{incident}} 影响确认中",
		Body:     "值班团队已接手 {{incident}}，正在确认影响范围和止血方案。请相关模块负责人保持在线并反馈最新指标。",
	},
	{
		ID:       "nt-sev3",
		Severity: SeveritySEV3,
		Channel:  "值班群",
		Subject:  "[SEV3] {{incident}} 处理中",
		Body:     "{{incident}} 已进入值班处理流程，当前影响有限。负责人将在完成初步排查后同步结论。",
	},
}

var localSuggestions = []Suggestion{
	{ID: "sg-impact", Severity: SeveritySEV1, Phase: PhaseDetected, Title: "先确认是否仍在扩散", Detail: "优先核对错误率、延迟和容量水位，判断影响是否仍在扩大。", Priority: 1},
	{ID: "sg-command", Severity: SeveritySEV1, Phase: PhaseTriage, Title: "建立单一指挥链", Detail: "明确总指挥、技术负责人和沟通负责人，避免多头决策。", Priority: 2},
	{ID: "sg-security", Severity: SeveritySEV1, Phase: PhaseTriage, Title: "并行评估数据与安全风险", Detail: "在止血同时检查敏感数据访问、审计日志和合规通知义务。", Priority: 3},
	{ID: "sg-contain", Severity: SeveritySEV1, Phase: PhaseMitigation, Title: "优先切断扩散路径", Detail: "先限流、隔离或降级非核心能力，再评估重启等不可逆动作。", Priority: 1},
	{ID: "sg-public", Severity: SeveritySEV1, Phase: PhaseMitigation, Title: "公开通告需双人确认", Detail: "公开信息离开组织后不可撤回，发送前确认影响范围和措辞。", Priority: 2},
	{ID: "sg-recover", Severity: SeveritySEV1, Phase: PhaseRecovery, Title: "分链路验证恢复", Detail: "除核心指标外，还需验证写入、异步任务和依赖方调用。", Priority: 2},
	{ID: "sg-close", Severity: SeveritySEV1, Phase: PhaseResolved, Title: "补齐不可逆动作审计", Detail: "归档确认人、执行时间、回滚条件和外部通知记录，再启动复盘。", Priority: 1},
	{ID: "sg-default", Severity: SeveritySEV2, Phase: PhaseDetected, Title: "锁定影响窗口", Detail: "记录首次告警时间、最近一次正常时间以及受影响的业务入口。", Priority: 2},
	{ID: "sg-rollback", Severity: SeveritySEV2, Phase: PhaseMitigation, Title: "准备回滚点", Detail: "在重启或切换前保留现场、日志和上一个稳定版本信息。", Priority: 1},
	{ID: "sg-customer", Severity: SeveritySEV2, Phase: PhaseRecovery, Title: "确认客户侧感知恢复", Detail: "检查重试流量、错误反馈和客服工单是否已回落。", Priority: 2},
	{ID: "sg-local", Severity: SeveritySEV3, Phase: PhaseTriage, Title: "缩小到单个故障域", Detail: "确认是否只影响单实例、单地域或单一非核心功能。", Priority: 1},
	{ID: "sg-local-fix", Severity: SeveritySEV3, Phase: PhaseMitigation, Title: "低风险动作优先", Detail: "优先采用限流、摘节点或重试，避免未评估的全局重启。", Priority: 2},
	{ID: "sg-local-check", Severity: SeveritySEV3, Phase: PhaseRecovery, Title: "观察一个完整周期", Detail: "至少观察一个业务高峰或完整监控周期，确认没有复发。", Priority: 2},
}

func notificationTemplateFor(severity Severity) NotificationTemplate {
	for _, template := range localNotificationTemplates {
		if template.Severity == severity {
			return template
		}
	}
	return localNotificationTemplates[len(localNotificationTemplates)-1]
}

func notificationTemplatesFor(severity Severity) []NotificationTemplate {
	templates := make([]NotificationTemplate, 0)
	for _, template := range localNotificationTemplates {
		if severity == "" || template.Severity == severity {
			templates = append(templates, template)
		}
	}
	return templates
}

func suggestionsFor(severity Severity, phase Phase) []Suggestion {
	suggestions := make([]Suggestion, 0)
	for _, suggestion := range localSuggestions {
		if suggestion.Severity != severity {
			continue
		}
		if suggestion.Phase == phase || phaseIndex(suggestion.Phase) <= phaseIndex(phase) {
			suggestions = append(suggestions, suggestion)
		}
	}
	sort.Slice(suggestions, func(i, j int) bool {
		if suggestions[i].Priority == suggestions[j].Priority {
			return phaseIndex(suggestions[i].Phase) < phaseIndex(suggestions[j].Phase)
		}
		return suggestions[i].Priority < suggestions[j].Priority
	})
	return suggestions
}
