package planner

import (
	"fmt"

	"tripapp/internal/domain"
)

// ConfirmItem 确认方案项并生成订单。已过期或可用性校验不通过时拒绝确认；
// 已确认项幂等返回原订单。
func (p *Planner) ConfirmItem(planID, itemID string) (domain.Order, error) {
	plan, ok := p.plans[planID]
	if !ok {
		return domain.Order{}, fmt.Errorf("plan %s not found", planID)
	}
	p.RefreshExpiry(planID)
	item, idx := findItem(plan, itemID)
	if idx < 0 {
		return domain.Order{}, fmt.Errorf("item %s not found", itemID)
	}
	if item.Status == domain.StatusConfirmed && item.OrderID != "" {
		if order, ok := p.orders[item.OrderID]; ok && !order.Cancelled {
			return *order, nil
		}
	}
	if item.Status == domain.StatusExpired {
		return domain.Order{}, fmt.Errorf("方案项已过期，无法确认：%s", joinReasons(item.ExpiredReasons))
	}
	slot, found := p.mock.CheckSlot(item.OfferID, item.Slot.ID)
	if !found || !slot.Available {
		return domain.Order{}, fmt.Errorf("所选时段当前不可用，无法确认")
	}
	offer, ok := p.mock.Query(item.OfferID)
	if !ok {
		return domain.Order{}, fmt.Errorf("供应商报价已下线")
	}

	now := p.mock.Now()
	validUntil, _ := p.mock.ValidUntil(item.OfferID)
	item.Slot = slot
	item.Price = offer.Price
	item.ValidUntil = validUntil
	item.CancellationRule = offer.CancellationRule
	item.Status = domain.StatusConfirmed

	order := domain.Order{
		ID:               fmt.Sprintf("ord-%d", len(p.orders)+1),
		PlanID:           planID,
		ItemID:           itemID,
		OfferID:          item.OfferID,
		Title:            item.Title,
		Kind:             item.Kind,
		Price:            offer.Price,
		Currency:         offer.Currency,
		Slot:             slot,
		ValidUntil:       validUntil,
		CreatedAt:        now,
		CancellationRule: offer.CancellationRule,
	}
	item.OrderID = order.ID
	p.orders[order.ID] = &order
	plan.UpdatedAt = now
	return order, p.persist()
}

// CancelOrder 取消订单并按规则计费；订单记录保留在 orders.json 中。
func (p *Planner) CancelOrder(orderID string) (domain.Order, error) {
	order, ok := p.orders[orderID]
	if !ok {
		return domain.Order{}, fmt.Errorf("order %s not found", orderID)
	}
	if order.Cancelled {
		return *order, fmt.Errorf("订单已取消")
	}
	now := p.mock.Now()
	hoursLeft := order.Slot.Start.Sub(now).Hours()
	if hoursLeft < float64(order.CancellationRule.FreeBeforeHours) {
		order.CancelFee = order.Price * order.CancellationRule.FeeRate
	}
	order.Cancelled = true
	order.CancelledAt = &now

	if plan, ok := p.plans[order.PlanID]; ok {
		if item, idx := findItem(plan, order.ItemID); idx >= 0 {
			item.Status = domain.StatusDraft
			item.OrderID = ""
		}
		plan.UpdatedAt = now
	}
	return *order, p.persist()
}
