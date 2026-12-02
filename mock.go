package main

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

type MockResponder struct {
	Now func() time.Time
}

func NewMockResponder() *MockResponder {
	return &MockResponder{Now: func() time.Time { return time.Now().UTC() }}
}

func (m *MockResponder) Respond(request MockRequest) MockResponse {
	prompt := strings.TrimSpace(request.Prompt)
	rules := []string{"deterministic-local-rules", "no-network"}
	answer := m.answerForPrompt(prompt, request.Action, rules)
	return MockResponse{
		Responder:   MockResponder,
		Answer:      answer,
		Model:       "local-mock-rule-v1",
		GeneratedAt: m.Now(),
		Rules:       rules,
	}
}

func (m *MockResponder) answerForPrompt(prompt string, action FeedbackAction, rules []string) string {
	lower := strings.ToLower(prompt)
	switch {
	case strings.Contains(prompt, "密码") || strings.Contains(lower, "password") || strings.Contains(prompt, "重置"):
		rules = append(rules, "knowledge:password-reset")
		return "重置密码的标准流程是：在登录页选择“忘记密码”，输入注册邮箱或手机号完成身份校验；系统发送一次性重置链接或验证码后，设置至少 12 位且包含字母、数字和符号的新密码。若未收到邮件，先检查垃圾邮件，再联系支持人员核对来源账号。"
	case strings.Contains(prompt, "json") || strings.Contains(lower, "atomic") || strings.Contains(prompt, "原子"):
		rules = append(rules, "knowledge:json-atomic-write")
		return "使用 Go 标准库处理 JSON 时，先用 encoding/json 序列化并缩进，再写入同目录临时文件；调用 File.Sync 后关闭文件，最后用 os.Rename 原子替换目标 JSON。这样读取方不会看到半写入文件，且不需要第三方依赖。"
	case strings.Contains(prompt, "订单") || strings.Contains(prompt, "发货") || strings.Contains(lower, "order") || strings.Contains(lower, "shipping"):
		rules = append(rules, "knowledge:order-fulfillment")
		return "请先核对订单号、下单时间和收货地址；客服应查询仓库拣货与物流轨迹。若超过承诺发货时效，应立即催促仓库、向用户同步预计发货时间，并按平台规则提供延期或补偿方案。"
	case strings.Contains(prompt, "退款") || strings.Contains(lower, "refund"):
		rules = append(rules, "knowledge:refund")
		return "退款处理需要核对订单状态、支付渠道和退款政策；审核通过后生成退款单，按原支付渠道退回，并向用户提供可追踪的退款单号与预计到账时间。"
	default:
		rules = append(rules, "generic-structured-answer")
		topic := truncateRunes(prompt, 48)
		return fmt.Sprintf("本地 Mock 回复：针对“%s”，应先确认用户目标与约束，再给出可执行步骤、验证方式和异常处理。此响应由 Go 标准库本地规则生成，不调用外部模型。", topic)
	}
}

func truncateRunes(value string, limit int) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "…"
}

func TokenizeSimilarityText(value string) map[string]struct{} {
	tokens := make(map[string]struct{})
	canonical := CanonicalText(value)
	for _, field := range strings.Fields(canonical) {
		var han []rune
		ascii := true
		for _, r := range field {
			if unicode.Is(unicode.Han, r) {
				han = append(han, r)
				ascii = false
			} else if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
				ascii = false
			}
		}
		if ascii && field != "" {
			tokens[field] = struct{}{}
			continue
		}
		for _, r := range han {
			tokens[string(r)] = struct{}{}
		}
		for i := 0; i+1 < len(han); i++ {
			tokens[string(han[i:i+2])] = struct{}{}
		}
	}
	return tokens
}

func SimilarityScore(expected, actual string) float64 {
	left := TokenizeSimilarityText(expected)
	right := TokenizeSimilarityText(actual)
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	intersection := 0
	for token := range left {
		if _, ok := right[token]; ok {
			intersection++
		}
	}
	jaccard := float64(intersection) / float64(len(left)+len(right)-intersection)
	overlap := float64(intersection) / float64(minInt(len(left), len(right)))
	score := 0.5*jaccard + 0.5*overlap
	if score < 0 {
		return 0
	}
	if score > 1 {
		return 1
	}
	return score
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
