package planner

import (
	"fmt"
	"sort"
	"time"

	"tripapp/internal/domain"
)

// RescheduleResult 返回改期后的方案、冲突列表与被联动重排的项。
type RescheduleResult struct {
	Plan            domain.Plan       `json:"plan"`
	Conflicts       []domain.Conflict `json:"conflicts"`
	RecomputedItems []string          `json:"recomputedItems"`
	KeptOrders      []string          `json:"keptOrders"`
}

// Reschedule 修改目标项时段，并沿依赖关系重算全部受影响项。
// 已确认（已有订单）的项不会被改动，订单原样保留；无法消解的冲突全部返回。
func (p *Planner) Reschedule(planID, itemID, targetSlotID string) (RescheduleResult, error) {
	plan, ok := p.plans[planID]
	if !ok {
		return RescheduleResult{}, fmt.Errorf("plan %s not found", planID)
	}
	p.RefreshExpiry(planID)
	target, idx := findItem(plan, itemID)
	if idx < 0 {
		return RescheduleResult{}, fmt.Errorf("item %s not found", itemID)
	}
	if target.OrderID != "" && !p.isCancelled(target.OrderID) {
		return RescheduleResult{}, fmt.Errorf("项 %s 已有确认订单，请先取消订单再改期（订单记录会保留）", target.Title)
	}
	offer, ok := p.mock.Query(target.OfferID)
	if !ok {
		return RescheduleResult{}, fmt.Errorf("供应商报价已下线")
	}
	var newSlot *domain.Slot
	for i := range offer.Slots {
		if offer.Slots[i].ID == targetSlotID {
			s := offer.Slots[i]
			newSlot = &s
			break
		}
	}
	if newSlot == nil {
		return RescheduleResult{}, fmt.Errorf("目标时段不存在")
	}
	if !newSlot.Available {
		return RescheduleResult{}, fmt.Errorf("目标时段当前不可用")
	}

	// 受影响集合：目标项 + 全部（传递）依赖它的项。
	affected := map[string]bool{itemID: true}
	for _, id := range dependents(plan, itemID) {
		affected[id] = true
	}

	target.Slot = *newSlot
	target.Status = domain.StatusDraft
	target.ExpiredReasons = nil

	// 按依赖拓扑顺序重排受影响项；已确认项跳过并保留订单。
	order := topoOrder(*plan)
	recomputed := []string{}
	kept := []string{}
	for _, id := range order {
		if !affected[id] || id == itemID {
			continue
		}
		item, _ := findItem(plan, id)
		if item.OrderID != "" && !p.isCancelled(item.OrderID) {
			kept = append(kept, item.OrderID)
			continue
		}
		recomputed = append(recomputed, id)
		p.repickSlot(plan, item)
	}

	plan.UpdatedAt = p.mock.Now()
	p.RefreshExpiry(planID)
	conflicts := p.ComputeConflicts(*plan)
	if err := p.persist(); err != nil {
		return RescheduleResult{}, err
	}
	return RescheduleResult{
		Plan:            *plan,
		Conflicts:       conflicts,
		RecomputedItems: recomputed,
		KeptOrders:      kept,
	}, nil
}

func (p *Planner) isCancelled(orderID string) bool {
	order, ok := p.orders[orderID]
	return ok && order.Cancelled
}

// repickSlot 在满足依赖顺序的前提下，为项挑选当前最早的可用时段。
func (p *Planner) repickSlot(plan *domain.Plan, item *domain.PlanItem) {
	offer, ok := p.mock.Query(item.OfferID)
	if !ok {
		item.Status = domain.StatusExpired
		item.ExpiredReasons = []string{"供应商报价已下线"}
		return
	}
	earliest := time.Time{}
	byID := map[string]domain.PlanItem{}
	for _, it := range plan.Items {
		byID[it.ID] = it
	}
	for _, depID := range item.DependsOn {
		if dep, ok := byID[depID]; ok && dep.Slot.End.After(earliest) {
			earliest = dep.Slot.End
		}
	}

	slots := append([]domain.Slot(nil), offer.Slots...)
	sort.Slice(slots, func(i, j int) bool { return slots[i].Start.Before(slots[j].Start) })
	for _, slot := range slots {
		if !slot.Available {
			continue
		}
		if !earliest.IsZero() && slot.Start.Before(earliest) {
			continue
		}
		item.Slot = slot
		item.Price = offer.Price
		item.ValidUntil, _ = p.mock.ValidUntil(item.OfferID)
		item.CancellationRule = offer.CancellationRule
		item.Status = domain.StatusDraft
		item.ExpiredReasons = nil
		return
	}
	item.Status = domain.StatusExpired
	item.ExpiredReasons = []string{"没有满足依赖顺序的可用时段"}
}

// topoOrder 返回按依赖关系排序的项 ID（被依赖者在前）。
func topoOrder(plan domain.Plan) []string {
	indeg := map[string]int{}
	adj := map[string][]string{}
	for _, item := range plan.Items {
		indeg[item.ID] = len(item.DependsOn)
		for _, dep := range item.DependsOn {
			adj[dep] = append(adj[dep], item.ID)
		}
	}
	// 稳定顺序：先按项在方案中的位置入队。
	var queue []string
	for _, item := range plan.Items {
		if indeg[item.ID] == 0 {
			queue = append(queue, item.ID)
		}
	}
	var order []string
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		order = append(order, cur)
		nexts := append([]string(nil), adj[cur]...)
		sort.Strings(nexts)
		for _, nxt := range nexts {
			indeg[nxt]--
			if indeg[nxt] == 0 {
				queue = append(queue, nxt)
			}
		}
	}
	// 存在环时把剩余项补到末尾，保证不丢项。
	if len(order) < len(plan.Items) {
		seen := map[string]bool{}
		for _, id := range order {
			seen[id] = true
		}
		for _, item := range plan.Items {
			if !seen[item.ID] {
				order = append(order, item.ID)
			}
		}
	}
	return order
}
