package rules

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type conditionPattern struct {
	regex   *regexp.Regexp
	field   string
	label   string
	unit    string
	builder func([]string) (string, string)
}

var conditionPatterns = []conditionPattern{
	{
		regex: regexp.MustCompile(`(?:订单金额|支付金额|订单总额|客单价|金额)\s*(超过|大于|高于|不低于|至少|达到|低于|小于|不足|少于|不超过|等于|为|>=|<=|>|<|=)\s*(?:¥)?\s*(\d+(?:\.\d+)?)\s*(万元|万|元|块)?`),
		field: "amount", label: "订单金额", unit: "元",
		builder: amountCondition,
	},
	{
		regex: regexp.MustCompile(`(?:客户等级|会员等级|客户|会员|等级)\s*(?:为|是|属于|达到|等于|=|:)\s*(VIP|黑金|钻石|黄金|白银|普通|优质|新客)`),
		field: "customer_tier", label: "客户等级",
		builder: textEqualityCondition,
	},
	{
		regex: regexp.MustCompile(`(?:地区|区域|省份|城市)\s*(?:为|是|属于|=|:)\s*([^，。,；;\s]+)`),
		field: "region", label: "区域",
		builder: textEqualityCondition,
	},
	{
		regex: regexp.MustCompile(`(?:支付|付款)[^\d]{0,10}(\d+)\s*次[^\d]{0,8}(?:失败)`),
		field: "failure_count", label: "连续失败次数", unit: "次",
		builder: countCondition,
	},
	{
		regex: regexp.MustCompile(`(?:连续|累计)[^\d]{0,6}(\d+)\s*次[^\d]{0,8}(?:失败)`),
		field: "failure_count", label: "连续失败次数", unit: "次",
		builder: countCondition,
	},
	{
		regex: regexp.MustCompile(`(?:超过|大于|高于|至少|达到)\s*(\d+(?:\.\d+)?)\s*(小时|个小时|分钟|天)\s*(?:未|没有|尚未)\s*(?:响应|处理|回复|跟进)`),
		field: "waiting_hours", label: "未响应时长", unit: "小时",
		builder: waitingCondition,
	},
	{
		regex: regexp.MustCompile(`(?:库存|stock)\s*(低于|少于|不足|超过|大于|<=|<|>=|>)\s*(\d+)\s*(件|个|台|套)?`),
		field: "stock", label: "可售库存", unit: "件",
		builder: stockCondition,
	},
	{
		regex: regexp.MustCompile(`(?:来源渠道|渠道)\s*(?:为|是|属于|=|:)\s*(小程序|App|APP|官网|门店|电话|企业微信|抖音)`),
		field: "channel", label: "来源渠道",
		builder: textEqualityCondition,
	},
	{
		regex: regexp.MustCompile(`(?:支付方式|付款方式)\s*(?:为|是|使用|=|:)\s*(微信支付|支付宝|银行卡|信用卡|余额)`),
		field: "payment_method", label: "支付方式",
		builder: textEqualityCondition,
	},
	{
		regex: regexp.MustCompile(`(?:工单状态|订单状态|状态)\s*(?:为|是|=|:)\s*(待付款|待处理|处理中|已发货|已完成|已取消|已关闭)`),
		field: "status", label: "业务状态",
		builder: textEqualityCondition,
	},
	{
		regex: regexp.MustCompile(`(?:备注|标题|内容|关键词)\s*(?:包含|含有|带有|包含关键词)\s*["']?([^"'，。,；;]+)["']?`),
		field: "content", label: "内容关键词",
		builder: containsCondition,
	},
}

func parseConditions(text string, event string) ([]Condition, []string) {
	conditions := make([]Condition, 0, 5)
	steps := make([]string, 0, 5)
	for _, pattern := range conditionPatterns {
		match := pattern.regex.FindStringSubmatch(text)
		if len(match) == 0 {
			continue
		}
		if hasField(conditions, pattern.field) {
			continue
		}
		operator, value := pattern.builder(match)
		condition := Condition{
			Field: pattern.field, Label: pattern.label,
			Operator: operator, Value: value, Unit: pattern.unit,
		}
		conditions = upsertCondition(conditions, condition)
		steps = append(steps, fmt.Sprintf("提取条件：%s %s %s%s", condition.Label, operatorLabel(condition.Operator), condition.Value, condition.Unit))
	}
	return conditions, steps
}

func amountCondition(match []string) (string, string) {
	return parseAmount(match)
}

func textEqualityCondition(match []string) (string, string) {
	return "eq", strings.TrimSpace(match[1])
}

func countCondition(match []string) (string, string) {
	return "gte", strings.TrimSpace(match[1])
}

func waitingCondition(match []string) (string, string) {
	return waitingConditionSpec(match)
}

func stockCondition(match []string) (string, string) {
	return normalizeOperator(match[1]), strings.TrimSpace(match[2])
}

func containsCondition(match []string) (string, string) {
	return "contains", strings.TrimSpace(match[1])
}

func waitingConditionSpec(match []string) (string, string) {
	value, _ := strconv.ParseFloat(match[1], 64)
	switch match[2] {
	case "分钟":
		value /= 60
	case "天":
		value *= 24
	}
	return "gte", strconv.FormatFloat(value, 'f', -1, 64)
}

func parseAmount(match []string) (string, string) {
	value, _ := strconv.ParseFloat(match[2], 64)
	switch match[3] {
	case "万", "万元":
		value *= 10000
	}
	return normalizeOperator(match[1]), strconv.FormatFloat(value, 'f', -1, 64)
}

func normalizeOperator(operator string) string {
	switch strings.TrimSpace(operator) {
	case "超过", "大于", "高于", ">":
		return "gt"
	case "不低于", "至少", "达到", ">=":
		return "gte"
	case "低于", "小于", "不足", "少于", "<":
		return "lt"
	case "不超过", "<=":
		return "lte"
	case "等于", "为", "=":
		return "eq"
	default:
		return "eq"
	}
}

func operatorLabel(operator string) string {
	switch operator {
	case "gt":
		return "大于"
	case "gte":
		return "不低于"
	case "lt":
		return "小于"
	case "lte":
		return "不超过"
	case "eq":
		return "等于"
	case "neq":
		return "不等于"
	case "contains":
		return "包含"
	default:
		return operator
	}
}

func upsertCondition(conditions []Condition, next Condition) []Condition {
	for index := range conditions {
		if conditions[index].Field == next.Field {
			conditions[index] = next
			return conditions
		}
	}
	return append(conditions, next)
}
