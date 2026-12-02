package store

import (
	"errors"
	"os"
	"time"
)

// SeedIfEmpty loads a deterministic demo dataset on first start so the review
// page has reports, an existing manual cluster and a withdrawn attachment.
func SeedIfEmpty(st *Store) error {
	var seeded bool
	err := st.View(func(db *dbShape) error {
		seeded = len(db.Reports) > 0
		return nil
	})
	if err != nil {
		return err
	}
	if seeded {
		return nil
	}
	if _, err := os.Stat(st.dir); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(st.dir, 0o755); err != nil {
			return err
		}
	}

	base := time.Now().UTC().Add(-72 * time.Hour)
	reports := []Report{
		{
			ID:      "rpt-1001",
			Source:  "portal",
			Symptom: "登录后点击用户头像，设置页面白屏并报空指针异常",
			Version: "v3.4.1",
			Path:    "web/profile/settings/page.ts",
			Repro: Repro{
				Steps: "登录 -> 点击右上角头像 -> 选择账号设置", Env: "Chrome 130 / Windows 11",
				Expected: "展示账号设置表单", Actual: "页面白屏，控制台出现 TypeError",
			},
			Attachments: []Attachment{
				{ID: "att-1001-a", Name: "whitescreen.png", Kind: "image/png", ContentRef: "evidence/1001-a", CreatedAt: base},
				{ID: "att-1001-b", Name: "console.log", Kind: "text/log", ContentRef: "evidence/1001-b", CreatedAt: base},
			},
			CreatedAt: base,
		},
		{
			ID:      "rpt-1002",
			Source:  "mobile-app",
			Symptom: "点击头像进入账号设置时白屏，控制台报空指针 TypeError",
			Version: "v3.4.2",
			Path:    "web/profile/settings/page.ts",
			Repro: Repro{
				Steps: "登录 -> 头像菜单 -> 账号设置", Env: "Chrome 131 / macOS 15",
				Expected: "正常打开设置页", Actual: "白屏并提示空指针",
			},
			Attachments: []Attachment{
				{ID: "att-1002-a", Name: "screen-recording.mov", Kind: "video/quicktime", ContentRef: "evidence/1002-a", CreatedAt: base.Add(2 * time.Hour)},
			},
			CreatedAt: base.Add(2 * time.Hour),
		},
		{
			ID:      "rpt-1003",
			Source:  "portal",
			Symptom: "导出报表时导出按钮无响应，网络面板没有请求发出",
			Version: "v3.4.1",
			Path:    "web/reports/export/button.ts",
			Repro: Repro{
				Steps: "打开报表中心 -> 筛选本月 -> 点击导出", Env: "Firefox 133 / Ubuntu 24.04",
				Expected: "触发下载", Actual: "按钮无反应",
			},
			Attachments: []Attachment{
				{ID: "att-1003-a", Name: "har-export.har", Kind: "application/har", ContentRef: "evidence/1003-a", CreatedAt: base.Add(4 * time.Hour)},
			},
			CreatedAt: base.Add(4 * time.Hour),
		},
		{
			ID:      "rpt-1004",
			Source:  "support-email",
			Symptom: "报表导出按钮点击后无响应，抓包看不到导出请求",
			Version: "v3.4.1",
			Path:    "web/reports/export/button.ts",
			Repro: Repro{
				Steps: "报表中心 -> 导出", Env: "Edge 130 / Windows 10",
				Expected: "开始下载报表", Actual: "没有任何反应",
			},
			Attachments: []Attachment{
				{ID: "att-1004-a", Name: "ticket-email.eml", Kind: "message/rfc822", ContentRef: "evidence/1004-a", CreatedAt: base.Add(6 * time.Hour), Withdrawn: true},
			},
			CreatedAt: base.Add(6 * time.Hour),
		},
		{
			ID:      "rpt-1005",
			Source:  "mobile-app",
			Symptom: "推送通知在后台收不到，前台时可以正常收到消息",
			Version: "v3.4.0",
			Path:    "mobile/push/service.kt",
			Repro: Repro{
				Steps: "切后台 -> 等待推送", Env: "Android 15 / Pixel 8",
				Expected: "收到通知栏消息", Actual: "无通知",
			},
			Attachments: []Attachment{
				{ID: "att-1005-a", Name: "logcat.txt", Kind: "text/log", ContentRef: "evidence/1005-a", CreatedAt: base.Add(8 * time.Hour)},
			},
			CreatedAt: base.Add(8 * time.Hour),
		},
	}

	for i := range reports {
		if err := st.IngestReport(&reports[i]); err != nil {
			return err
		}
	}

	// A pre-existing manual merge to prove incremental scans leave it alone.
	if _, err := st.Merge("", []string{"rpt-1003", "rpt-1004"},
		"报表导出按钮无响应", "相同路径与版本，症状均为导出请求未发出，人工确认重复", "seed"); err != nil {
		return err
	}
	if _, err := st.AddComment(firstClusterID(st), "seed",
		"1004 的邮件附件已被来源方撤回，其余证据仍然有效，合并保持不变"); err != nil {
		return err
	}
	return nil
}

func firstClusterID(st *Store) string {
	clusters, err := st.ListClusters()
	if err != nil || len(clusters) == 0 {
		return ""
	}
	return clusters[0].ID
}
