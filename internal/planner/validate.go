package planner

import (
	"fmt"

	"tripapp/internal/domain"
)

// Validate 对方案执行预算、可用性、取消规则三类校验，并附带冲突与过期提示。
func (p *Planner) Validate(planID string) (domain.ValidationReport, error) {
	plan, ok := p.plans[planID]
	if !ok {
		return domain.ValidationReport{}, fmt.Errorf("plan %s not found", planID)
	}
	p.RefreshExpiry(planID)

	report := domain.ValidationReport{
		TotalPrice: plan.TotalPrice(),
		Budget:     plan.Budget,
		Currency:   plan.Currency,
		Conflicts:  []domain.Conflict{},
		Violations: []domain.Violation{},
	}
	report.Conflicts = p.ComputeConflicts(*plan)

	for _, item := range plan.Items {
		offer, ok := p.mock.Query(item.OfferID)
		if !ok {
			report.Violations = append(report.Violations, domain.Violation{
				ItemID: item.ID, Code: "offer_gone", Severity: "error",
				Message: fmt.Sprintf("%s 的供应商报价已下线", item.Title),
			})
			continue
		}

		// 可用性校验：以 mock 实时数据为准。
		slot, found := p.mock.CheckSlot(item.OfferID, item.Slot.ID)
		if !found {
			report.Violations = append(report.Violations, domain.Violation{
				ItemID: item.ID, Code: "slot_gone", Severity: "error",
				Message: fmt.Sprintf("%s 的原时段已移除，需改期", item.Title),
			})
		} else if !slot.Available {
			report.Violations = append(report.Violations, domain.Violation{
				ItemID: item.ID, Code: "unavailable", Severity: "error",
				Message: fmt.Sprintf("%s 的所选时段已售罄/不可用", item.Title),
			})
		}

		// 价格变化属于警告（已标记过期，仍可查看但不能按原价确认）。
		if offer.Price != item.Price {
			report.Violations = append(report.Violations, domain.Violation{
				ItemID: item.ID, Code: "price_changed", Severity: "warning",
				Message: fmt.Sprintf("%s 价格 %.0f → %.0f，按最新价格重算", item.Title, item.Price, offer.Price),
			})
		}

		// 取消规则可确认性校验：临近开始时间的取消费用提示。
		report.Violations = append(report.Violations, p.checkCancellation(item)...)

		if len(item.ExpiredReasons) > 0 {
			report.Violations = append(report.Violations, domain.Violation{
				ItemID: item.ID, Code: "expired", Severity: "warning",
				Message: fmt.Sprintf("%s 已过期：%s", item.Title, joinReasons(item.ExpiredReasons)),
			})
		}
	}

	// 预算校验：按最新 mock 价格重算后对比预算。
	latestTotal := 0.0
	for _, item := range plan.Items {
		if offer, ok := p.mock.Query(item.OfferID); ok {
			latestTotal += offer.Price
		} else {
			latestTotal += item.Price
		}
	}
	report.TotalPrice = latestTotal
	if latestTotal > plan.Budget {
		report.Violations = append(report.Violations, domain.Violation{
			Code: "budget_exceeded", Severity: "error",
			Message: fmt.Sprintf("最新总价 %.0f %s 超出预算 %.0f %s（超 %.0f）",
				latestTotal, plan.Currency, plan.Budget, plan.Currency, latestTotal-plan.Budget),
		})
	}

	return report, p.persist()
}

// checkCancellation 依据 mock 当前时间评估取消费用。
func (p *Planner) checkCancellation(item domain.PlanItem) []domain.Violation {
	rule := item.CancellationRule
	if rule.FreeBeforeHours == 0 {
		return nil
	}
	hoursLeft := item.Slot.Start.Sub(p.mock.Now()).Hours()
	if hoursLeft < 0 {
		return []domain.Violation{{
			ItemID: item.ID, Code: "past_due", Severity: "warning",
			Message: fmt.Sprintf("%s 的时段已开始或结束", item.Title),
		}}
	}
	if hoursLeft < float64(rule.FreeBeforeHours) {
		fee := item.Price * rule.FeeRate
		return []domain.Violation{{
			ItemID: item.ID, Code: "cancel_fee", Severity: "warning",
			Message: fmt.Sprintf("%s 距开始仅剩 %.1f 小时，取消将收取 %.0f %s 手续费（%s）",
				item.Title, hoursLeft, fee, item.Currency, rule.Description),
		}}
	}
	return nil
}

func joinReasons(reasons []string) string {
	out := ""
	for i, r := range reasons {
		if i > 0 {
			out += "；"
		}
		out += r
	}
	return out
}
