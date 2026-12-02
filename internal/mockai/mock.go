// Package mockai is a fully local, deterministic stand-in for an external
// similarity/explanation service. No network access is performed: similar
// reasons and evidence gaps are derived from the report data itself.
package mockai

import (
	"fmt"
	"strings"

	"feedbackmerge/internal/store"
)

// SimilarReasons explains why two reports were considered similar based on the
// three scored dimensions.
func SimilarReasons(a, b store.Report, symptom, version, path float64) []string {
	var reasons []string
	if symptom >= 0.5 {
		reasons = append(reasons, fmt.Sprintf("症状描述高度重合（相似度 %.0f%%）：%q 与 %q",
			symptom*100, truncate(a.Symptom, 40), truncate(b.Symptom, 40)))
	} else if symptom > 0 {
		reasons = append(reasons, fmt.Sprintf("症状存在共同关键词（相似度 %.0f%%）", symptom*100))
	}
	if version == 1 {
		reasons = append(reasons, "两份报告来自完全相同的版本 "+a.Version)
	} else if version > 0 {
		reasons = append(reasons, fmt.Sprintf("版本同属一个主次版本线（%s / %s），疑似补丁级差异", a.Version, b.Version))
	}
	if path >= 0.8 {
		reasons = append(reasons, "问题定位到同一个路径末端 "+a.Path)
	} else if path > 0 {
		reasons = append(reasons, fmt.Sprintf("路径共享多个目录段（%.0f%% 重合）：%s / %s",
			path*100, a.Path, b.Path))
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "综合症状、版本与路径的加权分达到候选阈值")
	}
	return reasons
}

// EvidenceGaps lists what evidence is missing before a reviewer should confirm
// the merge. Deterministic, based purely on report completeness.
func EvidenceGaps(a, b store.Report) []string {
	var gaps []string
	if missingRepro(a) {
		gaps = append(gaps, "报告 "+a.ID+" 缺少完整复现步骤，无法验证问题可复现")
	}
	if missingRepro(b) {
		gaps = append(gaps, "报告 "+b.ID+" 缺少完整复现步骤，无法验证问题可复现")
	}
	if activeAttachments(a) == 0 {
		gaps = append(gaps, "报告 "+a.ID+" 没有可用附件（截图/日志），缺少直接证据")
	}
	if activeAttachments(b) == 0 {
		gaps = append(gaps, "报告 "+b.ID+" 没有可用附件（截图/日志），缺少直接证据")
	}
	if a.Version != b.Version {
		gaps = append(gaps, "版本不一致（"+a.Version+" vs "+b.Version+"），需确认是否同一缺陷")
	}
	if !strings.EqualFold(a.Path, b.Path) {
		gaps = append(gaps, "路径不完全一致，需要人工核对调用链是否相同")
	}
	if a.Repro.Env != "" && b.Repro.Env != "" && !strings.EqualFold(a.Repro.Env, b.Repro.Env) {
		gaps = append(gaps, "复现环境不同（"+a.Repro.Env+" vs "+b.Repro.Env+"），可能是环境相关问题")
	}
	if len(gaps) == 0 {
		gaps = append(gaps, "证据链完整，无明显缺口；仍建议人工二次确认复现步骤")
	}
	return gaps
}

func missingRepro(r store.Report) bool {
	return strings.TrimSpace(r.Repro.Steps) == "" || strings.TrimSpace(r.Repro.Actual) == ""
}

func activeAttachments(r store.Report) int {
	n := 0
	for _, att := range r.Attachments {
		if !att.Withdrawn {
			n++
		}
	}
	return n
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}
