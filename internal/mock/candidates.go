// Package mock 提供文章、模板、联系人三类资料候选的本地数据源，
// 不发起任何外部网络调用；新增资料通过服务接口写入同一资料池。
package mock

import (
	"time"

	"readinglist/internal/domain"
)

var baseTime = time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)

// Candidates 返回内置的本地候选资料池，覆盖各资源类型、版本与权限组合，
// 并刻意包含失效（archived/deleted）资料用于验证服务端过滤。
func Candidates() []domain.Resource {
	return []domain.Resource{
		{
			ID: "art-001", Type: domain.TypeArticle,
			Title: "季度目标拆解工作坊纪要", Summary: "按任务目标拆分里程碑与负责人的实战文章",
			Version: "2.1.0", MinVersion: "1.0.0", Status: domain.StatusActive,
			Goals: []string{"目标拆解", "进度跟踪"}, Permissions: []string{"doc.read", "plan.read"},
			Score: 92, UpdatedAt: baseTime,
		},
		{
			ID: "art-002", Type: domain.TypeArticle,
			Title: "跨团队权限治理指南", Summary: "权限授予、撤销与最小权限实践",
			Version: "3.0.1", MinVersion: "2.0.0", Status: domain.StatusActive,
			Goals: []string{"权限治理"}, Permissions: []string{"security.read"},
			Score: 88, UpdatedAt: baseTime.AddDate(0, 0, 2),
		},
		{
			ID: "art-003", Type: domain.TypeArticle,
			Title: "旧版排期模板说明（已归档）", Summary: "仅适用于 1.x 上下文的旧文章",
			Version: "1.8.0", MinVersion: "1.0.0", Status: domain.StatusArchived,
			Goals: []string{"进度跟踪"}, Permissions: []string{"doc.read"},
			Score: 60, UpdatedAt: baseTime.AddDate(0, 0, -30),
		},
		{
			ID: "tpl-001", Type: domain.TypeTemplate,
			Title: "项目周报模板", Summary: "含目标进展、风险与下周计划三段式结构",
			Version: "4.2.0", MinVersion: "3.0.0", Status: domain.StatusActive,
			Goals: []string{"进度跟踪", "风险同步"}, Permissions: []string{"template.use", "doc.read"},
			Score: 85, UpdatedAt: baseTime.AddDate(0, 0, 4),
		},
		{
			ID: "tpl-002", Type: domain.TypeTemplate,
			Title: "需求评审清单模板", Summary: "评审前自检权限、资源版本与依赖项",
			Version: "2.5.0", MinVersion: "2.0.0", Status: domain.StatusActive,
			Goals: []string{"目标拆解", "风险同步"}, Permissions: []string{"template.use"},
			Score: 79, UpdatedAt: baseTime.AddDate(0, 0, 6),
		},
		{
			ID: "tpl-003", Type: domain.TypeTemplate,
			Title: "废弃的立项模板", Summary: "已删除，任何项目都不应推荐",
			Version: "0.9.0", MinVersion: "0.9.0", Status: domain.StatusDeleted,
			Goals: []string{"目标拆解"}, Permissions: []string{"template.use"},
			Score: 40, UpdatedAt: baseTime.AddDate(0, 0, -60),
		},
		{
			ID: "con-001", Type: domain.TypeContact,
			Title: "林晚 · 项目管理顾问", Summary: "擅长目标拆解与跨团队排期协调",
			Version: "1.4.0", MinVersion: "1.0.0", Status: domain.StatusActive,
			Goals: []string{"目标拆解", "进度跟踪"}, Permissions: []string{"contact.view"},
			Score: 76, UpdatedAt: baseTime.AddDate(0, 0, 8),
		},
		{
			ID: "con-002", Type: domain.TypeContact,
			Title: "周衡 · 安全合规负责人", Summary: "权限模型与数据分级咨询联系人",
			Version: "2.0.0", MinVersion: "1.2.0", Status: domain.StatusActive,
			Goals: []string{"权限治理", "风险同步"}, Permissions: []string{"contact.view", "security.read"},
			Score: 81, UpdatedAt: baseTime.AddDate(0, 0, 10),
		},
	}
}
