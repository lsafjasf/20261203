package mockenrich

import (
	"strings"
	"time"

	"defectreview/internal/model"
)

// Enricher is intentionally local and deterministic. It never calls a network
// service and gives the reviewer an explicit suggestion to accept or reject.
type Enricher struct{}

type rule struct {
	keywords    []string
	component   string
	severity    string
	frequency   string
	environment string
	impact      string
	steps       string
	expected    string
	actual      string
	reason      string
	confidence  float64
}

var rules = []rule{
	{
		keywords:    []string{"导出", "下载", "报表", "csv", "excel"},
		component:   "报表中心",
		severity:    "高",
		frequency:   "3/5",
		environment: "Chrome 131 / Windows 11",
		impact:      "运营与财务团队约 120 人；日报导出链路受阻，可能延误结算，建议提供后台导出作为临时绕过方案。",
		steps:       "进入报表中心 → 选择日期范围 → 点击“导出 CSV” → 等待下载。",
		expected:    "10 秒内生成并下载 CSV 文件。",
		actual:      "进度条停在 99% 后请求超时，页面持续转圈。",
		reason:      "本地 mock 根据关键词“导出/报表”推断业务模块与影响范围",
		confidence:  0.88,
	},
	{
		keywords:    []string{"搜索", "筛选", "查询", "结果为空", "无结果"},
		component:   "搜索与筛选",
		severity:    "中",
		frequency:   "偶现",
		environment: "Chrome 131 / Android 14",
		impact:      "约 8% 的商品查询无结果，影响搜索转化；可引导用户使用分类页作为临时绕过方案。",
		steps:       "打开商品列表 → 输入关键词 → 应用价格筛选 → 提交查询。",
		expected:    "返回与关键词和筛选条件匹配的商品。",
		actual:      "结果区偶发显示为空，刷新后有时恢复。",
		reason:      "本地 mock 根据关键词“搜索/筛选”推断业务模块与影响范围",
		confidence:  0.84,
	},
	{
		keywords:    []string{"支付", "付款", "订单", "交易", "退款"},
		component:   "支付与订单",
		severity:    "严重",
		frequency:   "必现",
		environment: "iOS 18 / App 5.8.0",
		impact:      "影响移动端支付完成后的订单状态同步，预计涉及当日约 600 笔订单；需人工核对并补偿。",
		steps:       "登录移动端 → 选择商品 → 完成支付 → 返回订单列表。",
		expected:    "订单状态立即更新为“已支付”。",
		actual:      "支付成功但订单仍显示“待支付”。",
		reason:      "本地 mock 根据关键词“支付/订单”推断资金链路影响",
		confidence:  0.91,
	},
	{
		keywords:    []string{"登录", "密码", "验证码", "账号", "权限"},
		component:   "账号与登录",
		severity:    "高",
		frequency:   "必现",
		environment: "Chrome 131 / Windows 11",
		impact:      "全体用户登录链路受影响，预计 12,000 人无法进入系统；客服与内部运营均无法绕过。",
		steps:       "打开登录页 → 输入账号密码 → 点击登录。",
		expected:    "进入工作台。",
		actual:      "页面提示“服务繁忙”并停留在登录页。",
		reason:      "本地 mock 根据关键词“登录/账号”推断认证链路影响",
		confidence:  0.89,
	},
	{
		keywords:    []string{"上传", "附件", "图片", "文件"},
		component:   "附件上传",
		severity:    "高",
		frequency:   "4/5",
		environment: "Chrome 131 / macOS 15",
		impact:      "工单与审批附件无法归档，影响约 300 名一线人员的证据提交；需临时改用邮件附件。",
		steps:       "打开工单 → 点击上传附件 → 选择大于 5 MB 的文件。",
		expected:    "附件上传成功并显示缩略图。",
		actual:      "上传到 90% 后失败，控制台返回 413。",
		reason:      "本地 mock 根据关键词“上传/附件”推断文件链路影响",
		confidence:  0.86,
	},
	{
		keywords:    []string{"通知", "邮件", "短信", "推送", "消息"},
		component:   "消息通知",
		severity:    "中",
		frequency:   "偶现",
		environment: "服务端 / 邮件网关",
		impact:      "部分审批通知延迟，受影响用户约 2,000 人；关键审批可临时通过工作台催办。",
		steps:       "提交审批 → 等待审批人接收邮件或站内通知。",
		expected:    "2 分钟内送达通知。",
		actual:      "通知延迟超过 30 分钟，部分未送达。",
		reason:      "本地 mock 根据关键词“通知/消息”推断触达链路影响",
		confidence:  0.8,
	},
	{
		keywords:    []string{"崩溃", "闪退", "白屏", "无响应"},
		component:   "客户端稳定性",
		severity:    "严重",
		frequency:   "必现",
		environment: "iOS 18 / Android 14",
		impact:      "客户端在关键路径崩溃，用户无法继续操作；影响全部升级到最新版本的用户。",
		steps:       "启动客户端 → 进入首页 → 执行相关操作。",
		expected:    "页面正常渲染并可交互。",
		actual:      "页面白屏或应用闪退。",
		reason:      "本地 mock 根据关键词“崩溃/白屏”推断稳定性影响",
		confidence:  0.9,
	},
}

func (Enricher) Suggest(report *model.Report, now time.Time) map[string]model.Suggestion {
	text := collectText(report)
	matched := matchRule(text)
	values := map[string]string{
		model.FieldComponent:   matched.component,
		model.FieldSeverity:    matched.severity,
		model.FieldFrequency:   matched.frequency,
		model.FieldEnvironment: matched.environment,
		model.FieldSteps:       matched.steps,
		model.FieldExpected:    matched.expected,
		model.FieldActual:      matched.actual,
		model.FieldImpact:      matched.impact,
	}
	out := make(map[string]model.Suggestion)
	for _, name := range model.FieldOrder {
		value := strings.TrimSpace(values[name])
		if value == "" {
			continue
		}
		field := report.Fields[name]
		if field == nil {
			field = &model.FieldState{}
			report.Fields[name] = field
		}
		if strings.TrimSpace(field.Value) != "" {
			continue
		}
		out[name] = model.Suggestion{
			Field:       name,
			Value:       value,
			Confidence:  matched.confidence,
			Reason:      matched.reason,
			Status:      model.SuggestionPending,
			GeneratedAt: now.UTC(),
		}
	}
	return out
}

func collectText(report *model.Report) string {
	var b strings.Builder
	for _, name := range model.FieldOrder {
		if field := report.Fields[name]; field != nil {
			b.WriteString(field.Value)
			b.WriteByte('\n')
		}
	}
	for _, source := range report.Sources {
		if source.Withdrawn {
			continue
		}
		b.WriteString(source.Subject)
		b.WriteByte('\n')
		b.WriteString(source.Body)
		b.WriteByte('\n')
	}
	return strings.ToLower(b.String())
}

func matchRule(text string) rule {
	best := rule{
		component:   "未分类",
		severity:    "中",
		frequency:   "待复现",
		environment: "Web / 桌面端（待确认）",
		impact:      "影响范围待评估：请补充受影响用户数、业务线和临时绕过方案。",
		steps:       "请补充从初始状态到问题出现的可复现步骤。",
		expected:    "请补充符合预期的行为。",
		actual:      "请补充实际观察到的异常行为。",
		reason:      "本地 mock 未识别到明确关键词，给出通用补全建议",
		confidence:  0.55,
	}
	bestHits := 0
	for _, candidate := range rules {
		hits := 0
		for _, keyword := range candidate.keywords {
			if strings.Contains(text, keyword) {
				hits++
			}
		}
		if hits > bestHits {
			best = candidate
			bestHits = hits
		}
	}
	return best
}
