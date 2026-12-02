package rules

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

var (
	actionStart = regexp.MustCompile(`^(.*?)(?:时|的时候|后|的话)?[，,。；;]\s*(通知|提醒|告知|推送给|发送给|分配|指派|转交|升级|提升|标记|打标签|加上标签|创建工单|调用|触发)`)
	spaceRun    = regexp.MustCompile(`\s+`)
)

var eventCatalog = map[string]string{
	"order.created":      "订单创建",
	"order.refunded":     "订单退款",
	"payment.failed":     "支付失败",
	"payment.succeeded":  "支付成功",
	"ticket.created":     "工单创建",
	"ticket.no_response": "工单超时未响应",
	"inventory.low":      "库存不足",
	"customer.created":   "客户注册",
	"customer.updated":   "客户资料变更",
}

func EventLabel(event string) string {
	if label, ok := eventCatalog[event]; ok {
		return label
	}
	return "未识别事件"
}

func Parse(text string) ParseResult {
	original := strings.TrimSpace(text)
	normalized := normalizeNL(original)
	result := ParseResult{
		Rule: Rule{
			ID:          NewID("rule"),
			Name:        DeriveName(original, ""),
			Description: original,
			Status:      StatusDraft,
			Priority:    50,
			Trigger:     Trigger{Conditions: []Condition{}},
			Action:      Action{Type: "notify"},
			Version:     0,
			CreatedAt:   Now(),
			UpdatedAt:   Now(),
		},
		Steps: []string{},
	}

	event, eventReason := detectEvent(normalized)
	result.Rule.Trigger.Event = event
	result.Rule.Trigger.EventLabel = EventLabel(event)
	result.Rule.Name = DeriveName(original, result.Rule.Trigger.EventLabel)
	result.Steps = append(result.Steps, "识别触发场景："+result.Rule.Trigger.EventLabel+"（"+eventReason+"）")

	conditions, conditionSteps := parseConditions(normalized, event)
	result.Rule.Trigger.Conditions = conditions
	result.Steps = append(result.Steps, conditionSteps...)

	action, actionReason := detectAction(normalized)
	result.Rule.Action = action
	result.Steps = append(result.Steps, "识别执行动作："+actionLabel(action)+"（"+actionReason+"）")

	priority, priorityReason := detectPriority(normalized)
	result.Rule.Priority = priority
	result.Steps = append(result.Steps, priorityReason)

	result.Ambiguities = collectParseAmbiguities(normalized, result.Rule)
	result.Confidence = scoreConfidence(result.Rule, result.Ambiguities)
	result.Steps = append(result.Steps, fmt.Sprintf("结构化完成，置信度 %d%%", int(result.Confidence*100)))
	return result
}

func normalizeNL(text string) string {
	replacer := strings.NewReplacer(
		"，", ",", "。", ".", "：", ":", "；", ";", "！", "!", "？", "?",
		"（", "(", "）", ")", "　", " ", "￥", "¥", "Ｍ", "M",
	)
	text = replacer.Replace(text)
	text = spaceRun.ReplaceAllString(text, " ")
	return strings.TrimSpace(text)
}

func detectEvent(text string) (string, string) {
	text = stripActionClause(text)
	switch {
	case containsAny(text, "退款", "退货"):
		return "order.refunded", "命中关键词「退款」"
	case containsAny(text, "支付失败", "支付连续", "付款失败") || (containsAny(text, "支付", "付款") && containsAny(text, "失败", "异常")):
		return "payment.failed", "命中支付失败语义"
	case containsAny(text, "库存") && containsAny(text, "低于", "不足", "少于", "告急"):
		return "inventory.low", "命中库存不足语义"
	case containsAny(text, "订单", "下单"):
		return "order.created", "命中订单类事件"
	case containsAny(text, "支付", "付款") && containsAny(text, "成功", "完成"):
		return "payment.succeeded", "命中支付成功语义"
	case containsAny(text, "工单") && containsAny(text, "未响应", "超时", "未处理", "等待"):
		return "ticket.no_response", "命中工单超时语义"
	case containsAny(text, "工单"):
		return "ticket.created", "命中工单类事件"
	case containsAny(text, "注册", "新客户", "新用户"):
		return "customer.created", "命中客户注册语义"
	case containsAny(text, "客户", "用户", "会员"):
		return "customer.updated", "命中客户资料变更语义"
	default:
		return "", "未找到可映射的业务事件"
	}
}

func stripActionClause(text string) string {
	if match := actionStart.FindStringSubmatch(text); len(match) > 2 {
		return strings.TrimSpace(match[1])
	}
	return text
}

func detectPriority(text string) (int, string) {
	switch {
	case containsAny(strings.ToUpper(text), "P0", "S0", "最高优先级", "最高级", "致命"):
		return 100, "优先级映射：P0 / 最高级 → 100"
	case containsAny(strings.ToUpper(text), "P1", "S1", "高优先级", "紧急", "重要"):
		return 80, "优先级映射：高优先级 / P1 → 80"
	case containsAny(strings.ToUpper(text), "P3", "S3", "低优先级", "低优", "不紧急"):
		return 30, "优先级映射：低优先级 / P3 → 30"
	default:
		return 50, "未声明优先级，采用默认值 50"
	}
}

func collectParseAmbiguities(text string, rule Rule) []Issue {
	issues := make([]Issue, 0, 4)
	if rule.Trigger.Event == "" {
		issues = append(issues, Issue{
			Severity:   "error",
			Code:       "scope.event_missing",
			Message:    "无法确定规则监听的业务事件，启用后会成为跨事件的全局规则。",
			Suggestion: "补充明确对象，例如「订单」「支付失败」「工单超时」。",
		})
	}
	if rule.Action.Type == "" || (rule.Action.Type == "notify" && rule.Action.Target == "") {
		issues = append(issues, Issue{
			Severity:   "error",
			Code:       "action.target_missing",
			Message:    "已识别动作类型，但执行对象不明确。",
			Suggestion: "补充接收人或目标组，例如「通知客服主管」「分配给售后组」。",
		})
	}
	if len(rule.Trigger.Conditions) == 0 && rule.Trigger.Event != "" {
		issues = append(issues, Issue{
			Severity:   "warning",
			Code:       "scope.broad",
			Message:    "规则没有附加条件，将命中该场景下的所有事件，范围偏大。",
			Suggestion: "增加金额、等级、次数或时长等条件来收窄范围。",
		})
	}

	vague := []struct {
		word       string
		code       string
		suggestion string
	}{
		{"近期", "time.vague", "将「近期」替换为明确时间窗，例如 24 小时内。"},
		{"最近", "time.vague", "将「最近」替换为明确时间窗。"},
		{"大量", "threshold.vague", "为「大量」补充可计算阈值。"},
		{"高额", "threshold.vague", "为「高额」补充具体金额阈值。"},
		{"频繁", "threshold.vague", "将「频繁」改为次数或频率阈值。"},
		{"部分", "scope.vague", "将「部分」替换为可枚举的客户或区域条件。"},
		{"一些", "scope.vague", "将「一些」替换为明确的字段条件。"},
		{"尽快", "action.vague", "为响应时限补充 SLA 或具体截止时间。"},
		{"较长", "time.vague", "将「较长」替换为小时/天数阈值。"},
	}
	for _, item := range vague {
		if strings.Contains(text, item.word) {
			issues = append(issues, Issue{
				Severity:   "warning",
				Code:       item.code,
				Message:    "描述中包含范围模糊词「" + item.word + "」，不同员工可能理解不一致。",
				Suggestion: item.suggestion,
			})
		}
	}
	if strings.Contains(text, "连续") && !hasField(rule.Trigger.Conditions, "failure_count") {
		issues = append(issues, Issue{
			Severity:   "warning",
			Code:       "condition.count_missing",
			Message:    "「连续」缺少可用于计算的次数。",
			Suggestion: "补充「连续 N 次」，系统才能可靠匹配。",
		})
	}
	return issues
}

func scoreConfidence(rule Rule, issues []Issue) float64 {
	score := 0.48
	if rule.Trigger.Event != "" {
		score += 0.18
	}
	if len(rule.Trigger.Conditions) > 0 {
		score += 0.12
	}
	if rule.Action.Target != "" {
		score += 0.12
	}
	for _, issue := range issues {
		if issue.Severity == "error" {
			score -= 0.12
		} else {
			score -= 0.025
		}
	}
	if score < 0.2 {
		return 0.2
	}
	if score > 0.97 {
		return 0.97
	}
	return score
}

func actionLabel(action Action) string {
	switch action.Type {
	case "notify":
		return "通知"
	case "assign":
		return "分配"
	case "escalate":
		return "升级"
	case "tag":
		return "打标签"
	case "create_ticket":
		return "创建工单"
	case "webhook":
		return "调用 Webhook"
	case "email":
		return "发送邮件"
	default:
		return "待补充"
	}
}

func containsAny(text string, values ...string) bool {
	for _, value := range values {
		if strings.Contains(text, value) {
			return true
		}
	}
	return false
}

func hasField(conditions []Condition, field string) bool {
	for _, condition := range conditions {
		if condition.Field == field {
			return true
		}
	}
	return false
}

func isMostlyASCII(text string) bool {
	ascii := 0
	for _, r := range text {
		if r < unicode.MaxASCII {
			ascii++
		}
	}
	return len([]rune(text)) > 0 && ascii == len([]rune(text))
}
