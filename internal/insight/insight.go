package insight

import (
	"fmt"

	"github.com/lsafjasf/auditserver/internal/domain"
	"github.com/lsafjasf/auditserver/internal/mask"
	"github.com/lsafjasf/auditserver/internal/merge"
)

// Derive 基于申请当前状态，在本地提炼待确认项与风险提示。
// 不依赖任何外部服务，全部为确定性规则。
func Derive(app domain.MergedApplication, materials map[string]domain.Material) []domain.Insight {
	insights := make([]domain.Insight, 0)

	for _, f := range app.Fields {
		label := mask.Meta(f.Key).Label
		if f.Confirmed {
			if len(f.Evidence) == 0 {
				insights = append(insights, domain.Insight{
					Type: "risk", Severity: "medium", Field: f.Key,
					Message: fmt.Sprintf("字段「%s」已确认但缺少佐证材料", label),
				})
			}
			continue
		}
		if f.Conflicting {
			insights = append(insights, domain.Insight{
				Type: "risk", Severity: "high", Field: f.Key,
				Message: fmt.Sprintf("字段「%s」存在 %d 个冲突取值，需逐项对照后确认", label, len(f.Values)),
			})
		} else {
			insights = append(insights, domain.Insight{
				Type: "pending_item", Severity: "low", Field: f.Key,
				Message: fmt.Sprintf("字段「%s」尚未审核确认", label),
			})
		}
	}

	for _, c := range app.Conclusions {
		if c.Stale {
			insights = append(insights, domain.Insight{
				Type: "risk", Severity: "high", Field: c.Field,
				Message: fmt.Sprintf("第 %d 轮关于「%s」的结论因材料撤回已失效：%s",
					c.Round, mask.Meta(c.Field).Label, c.StaleReason),
			})
		}
	}

	for _, f := range app.Fields {
		for _, mid := range f.Evidence {
			if m, ok := materials[mid]; ok && m.Withdrawn {
				insights = append(insights, domain.Insight{
					Type: "risk", Severity: "medium", Field: f.Key,
					Message: fmt.Sprintf("字段「%s」引用的材料「%s」已撤回，需补充新证据",
						mask.Meta(f.Key).Label, m.Title),
				})
			}
		}
	}

	if len(app.SubmissionIDs) >= 3 {
		insights = append(insights, domain.Insight{
			Type: "risk", Severity: "low",
			Message: fmt.Sprintf("同一身份累计提交 %d 次，存在重复提交风险", len(app.SubmissionIDs)),
		})
	}

	if merge.HasConflict(app) && app.Status == "approved" {
		insights = append(insights, domain.Insight{
			Type: "risk", Severity: "high",
			Message: "申请已通过但仍存在未解决的冲突字段，请复核",
		})
	}

	return insights
}
