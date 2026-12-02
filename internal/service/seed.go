package service

import (
	"time"

	"defectreview/internal/model"
)

// SeedDemo creates a small, realistic inbox when the JSON store is first
// initialized. Pass -no-seed to start with an empty queue.
func (s *Service) SeedDemo() error {
	s.mu.RLock()
	hasReports := len(s.data.Reports) > 0
	s.mu.RUnlock()
	if hasReports {
		return nil
	}
	now := s.now()
	seed := []IntakeInput{
		{
			From:    "lin.qi@example.com",
			Subject: "导出报表一直转圈",
			Body:    "今天上午开始，在报表中心选择 11 月数据后点击导出，进度条一直转圈，最后提示请求超时。刷新页面后仍然复现。",
			Fields: map[string]string{
				"component": "报表中心",
			},
			ReceivedAt: timePtr(now.Add(-5 * time.Hour)),
		},
		{
			From:    "zhao.ming@example.com",
			Subject: "Re: 导出报表一直转圈",
			Body:    "补充环境：Chrome 131 / Windows 11。财务组也有两位同事遇到，换成 Safari 仍然失败。",
			Fields: map[string]string{
				"severity":    "高",
				"environment": "Chrome 131 / Windows 11",
			},
			ReceivedAt: timePtr(now.Add(-4 * time.Hour)),
		},
		{
			From:    "wang.wu@example.com",
			Subject: "回复: [Bug] 导出报表一直转圈",
			Body:    "我们这边影响更大，属于严重问题，昨天的结算报表也没能导出。请优先处理。",
			Fields: map[string]string{
				"severity": "严重",
			},
			ReceivedAt: timePtr(now.Add(-3 * time.Hour)),
		},
		{
			From:    "chen.yu@example.com",
			Subject: "搜索结果偶发为空",
			Body:    "商品搜索输入关键词后，应用价格筛选，结果区偶尔完全为空。刷新后有时恢复，无法稳定复现。",
			Fields: map[string]string{
				"component": "搜索与筛选",
			},
			ReceivedAt: timePtr(now.Add(-26 * time.Hour)),
		},
		{
			From:    "liu.ya@example.com",
			Subject: "Re: 搜索结果偶发为空",
			Body:    "补充：大概五次里会遇到一次，Android 和桌面端都有用户反馈。",
			Fields: map[string]string{
				"frequency": "偶现（约 1/5）",
			},
			ReceivedAt: timePtr(now.Add(-24 * time.Hour)),
		},
		{
			From:    "sun.lei@example.com",
			Subject: "移动端支付后订单状态未更新",
			Body:    "iPhone 支付成功后返回订单列表，订单仍显示待支付，重新进入页面也没有变化。已有用户联系客服。",
			Fields: map[string]string{
				"component":   "支付与订单",
				"severity":    "严重",
				"environment": "iOS 18 / App 5.8.0",
			},
			ReceivedAt: timePtr(now.Add(-2 * time.Hour)),
		},
	}
	results := make([]IntakeResult, 0, len(seed))
	for _, input := range seed {
		result, err := s.Intake(input)
		if err != nil {
			return err
		}
		results = append(results, result)
	}
	if len(results) > 0 {
		_, err := s.AddEvidence(results[0].ReportID, EvidenceInput{
			Name:    "导出超时-控制台.txt",
			Note:    "演示证据：导出请求在 60 秒后返回 504。",
			AddedBy: "演示数据",
		})
		if err != nil {
			return err
		}
	}
	if len(results) > 3 {
		_, err := s.Review(results[3].ReportID, ReviewInput{
			Actor: "演示数据",
			Decisions: []Decision{{
				Field:  model.FieldComponent,
				Action: "lock",
			}},
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func timePtr(t time.Time) *time.Time { return &t }
