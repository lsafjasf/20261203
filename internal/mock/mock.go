// Package mock 以本地确定性规则替代外部 AI 服务，
// 提供条款分类与截止日期建议，结果只依赖输入内容。
package mock

import (
	"strings"
	"time"
)

var categoryKeywords = []struct {
	category string
	keywords []string
}{
	// 顺序即优先级：更具体、更易误判的分类放在前面。
	{"违约", []string{"违约", "赔偿", "滞纳金", "罚金", "责任"}},
	{"知识产权", []string{"知识产权", "专利", "著作权", "商标", "许可"}},
	{"争议解决", []string{"仲裁", "诉讼", "管辖", "争议"}},
	{"付款", []string{"付款", "价款", "发票", "结算", "支付"}},
	{"保密", []string{"保密", "披露", "机密", "数据"}},
	{"终止", []string{"终止", "解除", "退出", "到期"}},
	{"交付", []string{"交付", "验收", "工期", "上线", "里程碑"}},
}

// ClassifyClause 根据条款标题与正文关键词给出分类，无命中时归入“一般条款”。
func ClassifyClause(title, text string) string {
	combined := title + " " + text
	for _, rule := range categoryKeywords {
		for _, kw := range rule.keywords {
			if strings.Contains(combined, kw) {
				return rule.category
			}
		}
	}
	return "一般条款"
}

// categoryLeadDays 不同分类建议的审阅预留工作日数（按自然日近似）。
var categoryLeadDays = map[string]int{
	"付款":   5,
	"违约":   7,
	"保密":   4,
	"知识产权": 8,
	"终止":   3,
	"交付":   6,
	"争议解决": 6,
	"一般条款": 3,
}

// SuggestDueDate 基于合同签署/解析时间与条款分类给出建议截止日期。
// 高复杂度分类预留更久，规则完全本地、可重复。
func SuggestDueDate(parsedAt time.Time, title, text string) time.Time {
	category := ClassifyClause(title, text)
	lead := categoryLeadDays[category]
	due := parsedAt.AddDate(0, 0, lead)
	// 截止时间对齐到当日 18:00，便于前端展示与风险计算。
	return time.Date(due.Year(), due.Month(), due.Day(), 18, 0, 0, 0, parsedAt.Location())
}

// CategoryLeadDays 暴露建议预留天数，供测试与前端解释使用。
func CategoryLeadDays(category string) int {
	if days, ok := categoryLeadDays[category]; ok {
		return days
	}
	return categoryLeadDays["一般条款"]
}
