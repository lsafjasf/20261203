package main

import (
	"fmt"
	"strings"
)

var phaseOrder = []Phase{
	PhaseDetected,
	PhaseTriage,
	PhaseMitigation,
	PhaseRecovery,
	PhaseResolved,
}

var phaseLabels = map[Phase]string{
	PhaseDetected:   "发现",
	PhaseTriage:     "分级研判",
	PhaseMitigation: "处置止损",
	PhaseRecovery:   "恢复验证",
	PhaseResolved:   "关闭复盘",
}

var severityLabels = map[Severity]string{
	SeveritySEV1: "SEV1 · 全局",
	SeveritySEV2: "SEV2 · 严重",
	SeveritySEV3: "SEV3 · 局部",
}

var taskTemplates = map[Severity][]TaskTemplate{
	SeveritySEV3: {
		{Key: "verify_impact", Title: "确认影响范围与受影响用户", Phase: PhaseTriage, DefaultOwner: "值班工程师"},
		{Key: "name_commander", Title: "指定值班负责人并建立沟通渠道", Phase: PhaseTriage, DefaultOwner: "值班经理"},
		{Key: "contain_blast", Title: "隔离故障域并执行止血", Phase: PhaseMitigation, DefaultOwner: "平台负责人"},
		{Key: "status_update", Title: "向受影响方发送状态更新", Phase: PhaseMitigation, DefaultOwner: "客户沟通"},
		{Key: "validate_recovery", Title: "验证核心指标恢复正常", Phase: PhaseRecovery, DefaultOwner: "SRE"},
		{Key: "close_review", Title: "保留证据并完成复盘归档", Phase: PhaseResolved, DefaultOwner: "事故经理"},
	},
	SeveritySEV2: {
		{Key: "verify_impact", Title: "确认影响范围与受影响用户", Phase: PhaseTriage, DefaultOwner: "值班工程师"},
		{Key: "name_commander", Title: "指定事故指挥官并建立作战室", Phase: PhaseTriage, DefaultOwner: "值班经理"},
		{Key: "stakeholder_bridge", Title: "同步业务与技术支持负责人", Phase: PhaseTriage, DefaultOwner: "事故指挥官"},
		{Key: "contain_blast", Title: "隔离故障域并执行止血", Phase: PhaseMitigation, DefaultOwner: "平台负责人"},
		{Key: "restart_primary", Title: "重启主实例或执行主备切换", Phase: PhaseMitigation, DefaultOwner: "基础设施负责人", Irreversible: true},
		{Key: "status_update", Title: "向受影响方发送状态更新", Phase: PhaseMitigation, DefaultOwner: "客户沟通"},
		{Key: "validate_recovery", Title: "验证核心指标恢复正常", Phase: PhaseRecovery, DefaultOwner: "SRE"},
		{Key: "close_review", Title: "保留证据并完成复盘归档", Phase: PhaseResolved, DefaultOwner: "事故经理"},
	},
	SeveritySEV1: {
		{Key: "verify_impact", Title: "确认影响范围、数据风险与受影响用户", Phase: PhaseTriage, DefaultOwner: "值班工程师"},
		{Key: "name_commander", Title: "指定事故总指挥并建立作战室", Phase: PhaseTriage, DefaultOwner: "技术负责人"},
		{Key: "stakeholder_bridge", Title: "拉通执行层、业务与支持负责人", Phase: PhaseTriage, DefaultOwner: "事故总指挥"},
		{Key: "security_review", Title: "评估数据安全与合规影响", Phase: PhaseTriage, DefaultOwner: "安全负责人"},
		{Key: "contain_blast", Title: "隔离故障域并执行全部止血措施", Phase: PhaseMitigation, DefaultOwner: "平台负责人"},
		{Key: "restart_primary", Title: "重启主实例或执行主备切换", Phase: PhaseMitigation, DefaultOwner: "基础设施负责人", Irreversible: true},
		{Key: "status_update", Title: "向受影响方及内部干系人同步进展", Phase: PhaseMitigation, DefaultOwner: "客户沟通"},
		{Key: "public_notice", Title: "发布公开事故通告", Phase: PhaseMitigation, DefaultOwner: "品牌沟通", Irreversible: true},
		{Key: "validate_recovery", Title: "联合业务验证全部核心链路", Phase: PhaseRecovery, DefaultOwner: "SRE"},
		{Key: "close_review", Title: "完成高管复盘与证据归档", Phase: PhaseResolved, DefaultOwner: "事故经理"},
	},
}

func validSeverity(severity Severity) bool {
	_, ok := taskTemplates[severity]
	return ok
}

func validPhase(phase Phase) bool {
	_, ok := phaseLabels[phase]
	return ok
}

func phaseIndex(phase Phase) int {
	for i, candidate := range phaseOrder {
		if candidate == phase {
			return i
		}
	}
	return -1
}

func nextPhase(phase Phase) (Phase, bool) {
	index := phaseIndex(phase)
	if index < 0 || index+1 >= len(phaseOrder) {
		return "", false
	}
	return phaseOrder[index+1], true
}

func phaseAllowsIrreversible(phase Phase) bool {
	return phaseIndex(phase) >= phaseIndex(PhaseMitigation)
}

func confirmationToken(task Task) string {
	return "CONFIRM-" + strings.ToUpper(task.Key)
}

func severityRank(severity Severity) int {
	switch severity {
	case SeveritySEV1:
		return 3
	case SeveritySEV2:
		return 2
	case SeveritySEV3:
		return 1
	default:
		return 0
	}
}

func validateTransition(from, to Phase) error {
	if !validPhase(to) {
		return fmt.Errorf("未知响应阶段 %q", to)
	}
	if from == to {
		return nil
	}
	expected, ok := nextPhase(from)
	if !ok || expected != to {
		return fmt.Errorf("响应阶段只能从 %q 前进到 %q", from, expected)
	}
	return nil
}
