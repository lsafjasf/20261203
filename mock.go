package main

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// 本地 mock：不依赖任何外部服务，确定性生成优惠示例与例外解释。

var mockBasePrices = []float64{99, 159, 200, 329, 459, 699}

// MockExample 为规则在指定地域生成一条优惠计算示例。
func MockExample(rule *Rule, region string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(rule.ID + "|" + region))
	base := mockBasePrices[int(h.Sum32())%len(mockBasePrices)]

	var final float64
	var desc string
	switch rule.Discount.Kind {
	case "percent":
		final = base * rule.Discount.Value / 100
		desc = fmt.Sprintf("按 %.0f%% 结算", rule.Discount.Value)
	default: // fixed
		final = base - rule.Discount.Value
		if final < 0 {
			final = 0
		}
		desc = fmt.Sprintf("立减 ¥%.0f", rule.Discount.Value)
	}
	return fmt.Sprintf("示例：%s 地区顾客购买原价 ¥%.0f 的商品，%s 后应付 ¥%.2f，节省 ¥%.2f。",
		region, base, desc, final, base-final)
}

// MockExceptionExplanation 为例外条目生成解释文案。
func MockExceptionExplanation(exc *Exception, rule *Rule) string {
	ruleName := ""
	priority := 0
	if rule != nil {
		ruleName = rule.Name
		priority = rule.Priority
	}
	var b strings.Builder
	fmt.Fprintf(&b, "例外说明：「%s」在 %s 地区不参与规则「%s」。", exc.Subject, exc.Region, ruleName)
	fmt.Fprintf(&b, "结算时该对象按原价计入，不享受优先级 %d 的叠加优惠；", priority)
	fmt.Fprintf(&b, "同单其他非例外商品仍可正常叠加。")
	return b.String()
}
