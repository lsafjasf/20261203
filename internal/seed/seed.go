// Package seed loads deterministic demo data on first startup.
package seed

import (
	"errors"
	"os"
	"path/filepath"

	"storycards/internal/domain"
	"storycards/internal/mockcandidates"
	"storycards/internal/service"
)

// Ensure writes demo issues and the role catalog once, when data is empty.
func Ensure(svc *service.Service, dataDir string) error {
	if _, err := os.Stat(filepath.Join(dataDir, service.IssuesFile)); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	samples := []struct {
		stableID string
		channel  string
		version  domain.IssueVersion
	}{
		{
			stableID: "ISSUE-1001", channel: "客服工单",
			version: domain.IssueVersion{
				Title: "登录页验证码偶发不显示", Description: "部分用户在登录页面看不到验证码图片，无法完成登录。",
				Reporter: "王芳",
				Acceptance: []domain.AcceptanceCriteria{
					{ID: "ac-1001-1", Text: "登录页验证码图片在弱网环境下 3 秒内加载完成", Priority: "P1"},
					{ID: "ac-1001-2", Text: "验证码加载失败时提供刷新入口与错误提示", Priority: "P2"},
				},
			},
		},
		{
			stableID: "ISSUE-1002", channel: "用户反馈群",
			version: domain.IssueVersion{
				Title: "登录验证码图片偶尔加载失败", Description: "移动端浏览器打开登录页时，验证码区域空白，刷新页面后偶发恢复。",
				Reporter: "李强",
				Acceptance: []domain.AcceptanceCriteria{
					{ID: "ac-1002-1", Text: "移动端登录页验证码首次加载成功率不低于 99%", Priority: "P1"},
					{ID: "ac-1002-2", Text: "验证码加载失败时提供刷新入口与错误提示", Priority: "P2"},
				},
			},
		},
		{
			stableID: "ISSUE-1003", channel: "运营周报",
			version: domain.IssueVersion{
				Title: "报表导出按钮在筛选后导出全量数据", Description: "运营人员配置筛选条件后点击导出，得到的仍是全量报表。",
				Reporter: "赵敏",
				Acceptance: []domain.AcceptanceCriteria{
					{ID: "ac-1003-1", Text: "导出文件只包含当前筛选条件命中的数据", Priority: "P1"},
					{ID: "ac-1003-2", Text: "导出任务在后台生成并在完成后通知运营人员", Priority: "P3"},
				},
			},
		},
	}
	for _, sample := range samples {
		if _, _, err := svc.IngestIssue(sample.version, sample.stableID, sample.channel); err != nil {
			return err
		}
	}
	return svc.SaveRoles(mockcandidates.Roles())
}
