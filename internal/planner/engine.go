// Package planner 实现方案校验、过期标记、改期冲突重算等核心逻辑。
package planner

import (
	"fmt"
	"time"

	"tripapp/internal/domain"
	"tripapp/internal/mocksvc"
	"tripapp/internal/store"
)

// Planner 聚合 mock 服务与 JSON 存储，维护运行时状态。
type Planner struct {
	mock    *mocksvc.MockService
	store   *store.Store
	plans   map[string]*domain.Plan
	orders  map[string]*domain.Order
	expired []domain.ExpiredEntry
}

// New 加载 JSON 状态；没有任何方案时返回空引擎，由 seed 包初始化。
func New(m *mocksvc.MockService, st *store.Store) (*Planner, error) {
	plans, err := st.LoadPlans()
	if err != nil {
		return nil, err
	}
	orders, err := st.LoadOrders()
	if err != nil {
		return nil, err
	}
	expired, err := st.LoadExpired()
	if err != nil {
		return nil, err
	}
	return &Planner{mock: m, store: st, plans: plans, orders: orders, expired: expired}, nil
}

// Mock 暴露 mock 服务给 HTTP 层做价格/时段变化演示。
func (p *Planner) Mock() *mocksvc.MockService { return p.mock }

// ListPlans 返回全部方案快照。
func (p *Planner) ListPlans() []domain.Plan {
	out := make([]domain.Plan, 0, len(p.plans))
	for _, plan := range p.plans {
		out = append(out, *plan)
	}
	return out
}

// GetPlan 按 ID 取方案。
func (p *Planner) GetPlan(id string) (domain.Plan, bool) {
	plan, ok := p.plans[id]
	if !ok {
		return domain.Plan{}, false
	}
	return *plan, true
}

// UpsertPlan 新建或整体替换方案，并立即做一次过期检测。
func (p *Planner) UpsertPlan(plan domain.Plan) error {
	plan.UpdatedAt = p.mock.Now()
	p.plans[plan.ID] = &plan
	p.RefreshExpiry(plan.ID)
	return p.persist()
}

// Orders 返回全部订单（含过期/已取消但保留的订单）。
func (p *Planner) Orders() []domain.Order {
	out := make([]domain.Order, 0, len(p.orders))
	for _, order := range p.orders {
		out = append(out, *order)
	}
	return out
}

// ExpiredEntries 返回过期项留痕。
func (p *Planner) ExpiredEntries() []domain.ExpiredEntry {
	return append([]domain.ExpiredEntry(nil), p.expired...)
}

// RefreshAll 对所有方案执行一次过期检测并落盘。
func (p *Planner) RefreshAll() {
	changed := false
	for id := range p.plans {
		if ids := p.RefreshExpiry(id); len(ids) > 0 {
			changed = true
		}
	}
	if changed {
		_ = p.persist()
	}
}

func (p *Planner) persist() error {
	if err := p.store.SavePlans(p.plans); err != nil {
		return err
	}
	if err := p.store.SaveOrders(p.orders); err != nil {
		return err
	}
	return p.store.SaveExpired(p.expired)
}

// findItem 在方案中定位项及其下标。
func findItem(plan *domain.Plan, itemID string) (*domain.PlanItem, int) {
	for i := range plan.Items {
		if plan.Items[i].ID == itemID {
			return &plan.Items[i], i
		}
	}
	return nil, -1
}

// dependents 返回（传递）依赖 itemID 的全部项，含间接依赖。
func dependents(plan *domain.Plan, itemID string) []string {
	adj := map[string][]string{}
	for _, item := range plan.Items {
		for _, dep := range item.DependsOn {
			adj[dep] = append(adj[dep], item.ID)
		}
	}
	seen := map[string]bool{}
	queue := append([]string(nil), adj[itemID]...)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		queue = append(queue, adj[cur]...)
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	return out
}

// RefreshExpiry 对照 mock 当前报价，标记价格、时段、可用性、报价有效期变化。
// 已确认项只标记过期并保留订单；草稿项回到草稿状态等待重新确认。
func (p *Planner) RefreshExpiry(planID string) []string {
	plan, ok := p.plans[planID]
	if !ok {
		return nil
	}
	now := p.mock.Now()
	var changed []string
	for i := range plan.Items {
		item := &plan.Items[i]
		reasons := p.expiryReasons(*item, now)
		item.ExpiredReasons = reasons
		isExpired := len(reasons) > 0
		wasExpired := item.Status == domain.StatusExpired
		if isExpired {
			if item.Status != domain.StatusExpired {
				item.Status = domain.StatusExpired
			}
			p.recordExpired(planID, *item, reasons)
			if !wasExpired {
				changed = append(changed, item.ID)
			}
		} else if item.Status == domain.StatusExpired {
			if item.OrderID != "" {
				item.Status = domain.StatusConfirmed
			} else {
				item.Status = domain.StatusDraft
			}
		}
		// 订单保留：无论方案项处于过期还是恢复状态，都同步过期标志。
		if item.OrderID != "" {
			if order, ok := p.orders[item.OrderID]; ok {
				order.Expired = isExpired
			}
		}
	}
	plan.UpdatedAt = now
	return changed
}

// expiryReasons 汇总单个项当前的全部过期原因。
func (p *Planner) expiryReasons(item domain.PlanItem, now time.Time) []string {
	var reasons []string
	offer, ok := p.mock.Query(item.OfferID)
	if !ok {
		return append(reasons, "供应商报价已下线")
	}
	if !now.Before(item.ValidUntil) {
		reasons = append(reasons, fmt.Sprintf("报价已于 %s 到期", item.ValidUntil.Format("01-02 15:04")))
	}
	if offer.Price != item.Price {
		reasons = append(reasons, fmt.Sprintf("价格变化：%s %.0f → %.0f", item.Currency, item.Price, offer.Price))
	}
	var matched *domain.Slot
	for _, s := range offer.Slots {
		if s.ID == item.Slot.ID {
			sCopy := s
			matched = &sCopy
			break
		}
	}
	if matched == nil {
		reasons = append(reasons, "原预订时段已被移除")
		return reasons
	}
	if !matched.Start.Equal(item.Slot.Start) || !matched.End.Equal(item.Slot.End) {
		reasons = append(reasons, "时段发生变化，需重新核对")
	}
	if !matched.Available {
		reasons = append(reasons, "当前时段已售罄/不可用")
	}
	return reasons
}

func (p *Planner) recordExpired(planID string, item domain.PlanItem, reasons []string) {
	for _, e := range p.expired {
		if e.ItemID == item.ID && equalReasons(e.Reasons, reasons) {
			return
		}
	}
	p.expired = append(p.expired, domain.ExpiredEntry{
		ID:         fmt.Sprintf("exp-%d", len(p.expired)+1),
		PlanID:     planID,
		ItemID:     item.ID,
		OfferID:    item.OfferID,
		Title:      item.Title,
		Kind:       item.Kind,
		Reasons:    append([]string(nil), reasons...),
		RecordedAt: p.mock.Now(),
		OrderKept:  item.OrderID != "",
	})
}

func equalReasons(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ComputeConflicts 检查依赖顺序与同类时段重叠。
func (p *Planner) ComputeConflicts(plan domain.Plan) []domain.Conflict {
	conflicts := []domain.Conflict{}
	byID := map[string]domain.PlanItem{}
	for _, item := range plan.Items {
		byID[item.ID] = item
	}
	for _, item := range plan.Items {
		for _, depID := range item.DependsOn {
			dep, ok := byID[depID]
			if !ok {
				conflicts = append(conflicts, domain.Conflict{
					ItemID: item.ID, Reason: "依赖项不存在", Against: depID,
				})
				continue
			}
			if dep.Slot.End.After(item.Slot.Start) {
				conflicts = append(conflicts, domain.Conflict{
					ItemID: item.ID, Against: depID,
					Reason: fmt.Sprintf("依赖项 %s 结束晚于本项开始", dep.Title),
				})
			}
		}
	}
	for i := 0; i < len(plan.Items); i++ {
		for j := i + 1; j < len(plan.Items); j++ {
			a, b := plan.Items[i], plan.Items[j]
			if a.Kind != b.Kind || a.Kind == domain.KindLodging {
				continue
			}
			if overlaps(a.Slot, b.Slot) {
				conflicts = append(conflicts, domain.Conflict{
					ItemID: a.ID, Against: b.ID,
					Reason: fmt.Sprintf("与 %s 时段重叠", b.Title),
				})
			}
		}
	}
	return conflicts
}

func overlaps(a, b domain.Slot) bool {
	return a.Start.Before(b.End) && b.Start.Before(a.End)
}
