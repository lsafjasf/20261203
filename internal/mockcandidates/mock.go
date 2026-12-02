// Package mockcandidates generates role and goal candidates locally without
// calling any external service. Output is deterministic so tests are stable.
package mockcandidates

import (
	"sort"
	"strings"

	"storycards/internal/domain"
)

var catalog = []domain.Role{
	{ID: "role_end_user", Name: "终端用户", Description: "使用系统完成日常操作的用户", Keywords: []string{"登录", "页面", "通知", "搜索", "展示", "支付", "下单", "消息"}},
	{ID: "role_ops", Name: "运营人员", Description: "负责配置活动、审核内容与跟进问题的运营", Keywords: []string{"配置", "审核", "统计", "报表", "导出", "活动", "标签"}},
	{ID: "role_admin", Name: "管理员", Description: "管理账号、权限与系统参数的管理员", Keywords: []string{"权限", "账号", "角色", "安全", "审计", "后台", "封禁"}},
	{ID: "role_integration", Name: "对接系统", Description: "通过接口与本系统交互的上下游系统", Keywords: []string{"接口", "回调", "同步", "推送", "api", "第三方", "超时"}},
}

// Roles returns the full local role catalog.
func Roles() []domain.Role {
	out := make([]domain.Role, len(catalog))
	copy(out, catalog)
	return out
}

// RoleCandidates scores roles against the supplied text and returns the best
// matches first. Ties are broken by role ID for deterministic ordering.
func RoleCandidates(text string, limit int) []domain.Role {
	type scored struct {
		role  domain.Role
		score int
	}
	lowered := strings.ToLower(text)
	scoredRoles := make([]scored, 0, len(catalog))
	for _, role := range catalog {
		hits := 0
		for _, keyword := range role.Keywords {
			if strings.Contains(lowered, strings.ToLower(keyword)) {
				hits++
			}
		}
		scoredRoles = append(scoredRoles, scored{role: role, score: hits})
	}
	sort.SliceStable(scoredRoles, func(i, j int) bool {
		if scoredRoles[i].score != scoredRoles[j].score {
			return scoredRoles[i].score > scoredRoles[j].score
		}
		return scoredRoles[i].role.ID < scoredRoles[j].role.ID
	})
	if limit <= 0 || limit > len(scoredRoles) {
		limit = len(scoredRoles)
	}
	out := make([]domain.Role, 0, limit)
	for _, item := range scoredRoles[:limit] {
		out = append(out, item.role)
	}
	return out
}

// GoalCandidates builds deterministic goal suggestions from the role and the
// card title/description text.
func GoalCandidates(role domain.Role, text string, limit int) []domain.GoalCandidate {
	cleaned := strings.TrimSpace(text)
	segments := strings.FieldsFunc(cleaned, func(r rune) bool {
		return r == '，' || r == '。' || r == '；' || r == ',' || r == '.' || r == ';' || r == '\n'
	})
	candidates := make([]domain.GoalCandidate, 0, len(segments)+1)
	seen := map[string]bool{}
	for idx, segment := range segments {
		segment = strings.TrimSpace(segment)
		if segment == "" || seen[segment] {
			continue
		}
		seen[segment] = true
		candidates = append(candidates, domain.GoalCandidate{
			RoleID: role.ID,
			Text:   "作为" + role.Name + "，希望" + segment,
			Score:  0.9 - float64(idx)*0.05,
		})
	}
	if len(candidates) == 0 {
		candidates = append(candidates, domain.GoalCandidate{
			RoleID: role.ID,
			Text:   "作为" + role.Name + "，希望顺利完成相关操作",
			Score:  0.5,
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		return candidates[i].Text < candidates[j].Text
	})
	if limit > 0 && limit < len(candidates) {
		candidates = candidates[:limit]
	}
	return candidates
}
