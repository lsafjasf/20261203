// Package seed 负责在首次启动（无 JSON 数据）时构建示例行程方案。
package seed

import (
	"fmt"

	"tripapp/internal/domain"
	"tripapp/internal/mocksvc"
	"tripapp/internal/planner"
)

// EnsureDefaultPlan 在没有任何方案时创建杭州周末行示例方案。
func EnsureDefaultPlan(p *planner.Planner, m *mocksvc.MockService) error {
	if len(p.ListPlans()) > 0 {
		return nil
	}

	specs := []struct {
		id        string
		offerID   string
		slotIndex int
		dependsOn []string
	}{
		{id: "item-train", offerID: "tr-train-01", slotIndex: 0},
		{id: "item-hotel", offerID: "ld-hotel-01", slotIndex: 0, dependsOn: []string{"item-train"}},
		{id: "item-boat", offerID: "ac-boat-01", slotIndex: 0, dependsOn: []string{"item-hotel"}},
		{id: "item-show", offerID: "ac-show-01", slotIndex: 0, dependsOn: []string{"item-boat"}},
	}

	items := make([]domain.PlanItem, 0, len(specs))
	for _, spec := range specs {
		offer, ok := m.Query(spec.offerID)
		if !ok {
			return fmt.Errorf("seed offer %s missing", spec.offerID)
		}
		if spec.slotIndex >= len(offer.Slots) {
			return fmt.Errorf("seed slot missing for %s", spec.offerID)
		}
		slot := offer.Slots[spec.slotIndex]
		validUntil, _ := m.ValidUntil(spec.offerID)
		items = append(items, domain.PlanItem{
			ID:               spec.id,
			Kind:             offer.Kind,
			Title:            offer.Title,
			OfferID:          offer.ID,
			Slot:             slot,
			Price:            offer.Price,
			Currency:         offer.Currency,
			ValidUntil:       validUntil,
			Status:           domain.StatusDraft,
			DependsOn:        append([]string(nil), spec.dependsOn...),
			CancellationRule: offer.CancellationRule,
		})
	}

	plan := domain.Plan{
		ID:          "plan-hz-weekend",
		Name:        "杭州西湖周末行",
		Destination: "杭州",
		Budget:      3000,
		Currency:    "CNY",
		Items:       items,
	}
	return p.UpsertPlan(plan)
}
