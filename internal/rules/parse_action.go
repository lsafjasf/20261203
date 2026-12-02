package rules

import (
	"regexp"
	"strings"
)

var (
	emailPattern = regexp.MustCompile(`[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`)
	urlPattern   = regexp.MustCompile(`https?://[^\s，。,；;]+`)
	assignTarget = regexp.MustCompile(`(?:分配给|转交给|指派给|交给|分派给)\s*([^，。,；;\s]+)`)
	notifyTarget = regexp.MustCompile(`(?:通知给|推送给|发送给|通知|提醒|告知)\s*([^，。,；;\s]+)`)
	tagTarget    = regexp.MustCompile(`(?:标记为|打上|加上|打)\s*["“]?([^，。,；;"”]+)["”]?\s*(?:标签)?`)
)

func detectAction(text string) (Action, string) {
	actionText := actionClause(text)
	upper := strings.ToUpper(actionText)
	switch {
	case containsAny(actionText, "升级", "升级为", "提级"):
		target := "高优先级工单"
		switch {
		case containsAny(upper, "P1", "高优", "紧急"):
			target = "P1 高优先级工单"
		case containsAny(upper, "P0", "最高"):
			target = "P0 最高优先级工单"
		}
		return Action{Type: "escalate", Target: target, Detail: actionText}, "命中「升级」动作"
	case containsAny(actionText, "创建工单", "新建工单", "自动建单"):
		return Action{Type: "create_ticket", Target: "售后工单池", Detail: actionText}, "命中自动建单动作"
	case containsAny(actionText, "分配给", "指派给", "转交给", "交给", "分派给"):
		target := firstCapture(assignTarget, actionText)
		if target == "" {
			target = "待分配队列"
		}
		return Action{Type: "assign", Target: cleanTarget(target), Detail: actionText}, "命中「分配」动作"
	case containsAny(actionText, "调用 Webhook", "调用Webhook", "触发 Webhook", "触发Webhook"):
		target := urlPattern.FindString(actionText)
		if target == "" {
			target = "业务 Webhook"
		}
		return Action{Type: "webhook", Target: target, Detail: actionText}, "命中 Webhook 动作"
	case containsAny(actionText, "发送邮件", "发邮件", "邮件通知"):
		target := emailPattern.FindString(actionText)
		if target == "" {
			target = "默认收件组"
		}
		return Action{Type: "email", Target: target, Detail: actionText}, "命中邮件动作"
	case containsAny(actionText, "通知", "提醒", "告知", "推送", "发送消息"):
		target := firstCapture(notifyTarget, actionText)
		if target == "" {
			target = ""
		}
		return Action{Type: "notify", Target: cleanTarget(target), Detail: actionText}, "命中「通知」动作"
	case containsAny(actionText, "标记", "打标签", "加上标签"):
		target := firstCapture(tagTarget, actionText)
		if target == "" {
			target = "待补充标签"
		}
		return Action{Type: "tag", Target: cleanTarget(target), Detail: actionText}, "命中「标签」动作"
	default:
		return Action{Type: "", Target: "", Detail: actionText}, "未识别执行动作"
	}
}

func actionClause(text string) string {
	markers := []string{"通知", "提醒", "告知", "推送给", "发送给", "分配给", "指派给", "转交给", "升级为", "升级", "提升为", "提升", "标记为", "打标签", "加上标签", "创建工单", "调用 ", "触发 "}
	index := -1
	for _, marker := range markers {
		if found := strings.Index(text, marker); found >= 0 && (index < 0 || found < index) {
			index = found
		}
	}
	if index < 0 {
		return ""
	}
	return strings.TrimSpace(strings.Trim(text[index:], "，。,；; "))
}

func firstCapture(pattern *regexp.Regexp, text string) string {
	match := pattern.FindStringSubmatch(text)
	if len(match) < 2 {
		return ""
	}
	return match[1]
}

func cleanTarget(target string) string {
	target = strings.TrimSpace(target)
	target = strings.Trim(target, "，。,；;\"“”'")
	for _, suffix := range []string{"优先跟进", "跟进", "处理", "进行", "尽快", "立即", "优先", "并通知", "补货", "复核", "审核", "审批", "确认", "介入", "重试"} {
		if index := strings.Index(target, suffix); index > 0 && strings.HasSuffix(target, suffix) {
			target = target[:index]
			break
		}
	}
	return strings.TrimSpace(target)
}
