package planner_test

import (
	"testing"
	"time"

	"tripapp/internal/domain"
	"tripapp/internal/mocksvc"
	"tripapp/internal/planner"
	"tripapp/internal/seed"
	"tripapp/internal/store"
)

func newTestPlanner(t *testing.T) (*planner.Planner, *mocksvc.MockService) {
	t.Helper()
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	mock := mocksvc.New(base)
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	plnr, err := planner.New(mock, st)
	if err != nil {
		t.Fatalf("planner: %v", err)
	}
	if err := seed.EnsureDefaultPlan(plnr, mock); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return plnr, mock
}

const planID = "plan-hz-weekend"

func TestInitialPlanIsValid(t *testing.T) {
	plnr, _ := newTestPlanner(t)
	report, err := plnr.Validate(planID)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if len(report.Conflicts) != 0 {
		t.Fatalf("expected no conflicts, got %v", report.Conflicts)
	}
	for _, v := range report.Violations {
		if v.Severity == "error" {
			t.Fatalf("unexpected error violation: %v", v)
		}
	}
	if report.TotalPrice >= report.Budget {
		t.Fatalf("expected plan within budget, total=%v budget=%v", report.TotalPrice, report.Budget)
	}
}

func TestPriceChangeMarksExpiredAndBreaksBudget(t *testing.T) {
	plnr, mock := newTestPlanner(t)

	order, err := plnr.ConfirmItem(planID, "item-hotel")
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}

	if _, err := mock.AdjustPrice("ld-hotel-01", 5000); err != nil {
		t.Fatalf("adjust price: %v", err)
	}
	plnr.RefreshExpiry(planID)

	plan, _ := plnr.GetPlan(planID)
	var hotel *domain.PlanItem
	for i := range plan.Items {
		if plan.Items[i].ID == "item-hotel" {
			hotel = &plan.Items[i]
		}
	}
	if hotel.Status != domain.StatusExpired {
		t.Fatalf("expected expired, got %s", hotel.Status)
	}
	if hotel.OrderID == "" {
		t.Fatal("confirmed order must be retained after expiry")
	}
	if kept := plnr.Orders(); len(kept) != 1 || !kept[0].Expired {
		t.Fatalf("expected retained expired order, got %+v", kept)
	}
	if order.ID != hotel.OrderID {
		t.Fatalf("order id changed: %s != %s", order.ID, hotel.OrderID)
	}

	report, _ := plnr.Validate(planID)
	foundBudget := false
	for _, v := range report.Violations {
		if v.Code == "budget_exceeded" && v.Severity == "error" {
			foundBudget = true
		}
	}
	if !foundBudget {
		t.Fatalf("expected budget_exceeded error, got %+v", report.Violations)
	}

	if _, err := plnr.ConfirmItem(planID, "item-hotel"); err == nil {
		t.Fatal("expired item must not be confirmable")
	}
}

func TestAvailabilityChangeBlocksConfirmation(t *testing.T) {
	plnr, mock := newTestPlanner(t)
	if err := mock.SetAvailability("tr-train-01", "tr-train-01-s1", false); err != nil {
		t.Fatalf("set availability: %v", err)
	}
	if _, err := plnr.ConfirmItem(planID, "item-train"); err == nil {
		t.Fatal("unavailable slot must not be confirmed")
	}
}

func TestRescheduleRecomputesDependentsAndKeepsOrders(t *testing.T) {
	plnr, _ := newTestPlanner(t)

	if _, err := plnr.ConfirmItem(planID, "item-hotel"); err != nil {
		t.Fatalf("confirm hotel: %v", err)
	}

	result, err := plnr.Reschedule(planID, "item-boat", "ac-boat-01-s2")
	if err != nil {
		t.Fatalf("reschedule: %v", err)
	}
	found := false
	for _, id := range result.RecomputedItems {
		if id == "item-show" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected item-show to be recomputed along dependency, got %v", result.RecomputedItems)
	}
	if len(result.Conflicts) != 0 {
		t.Fatalf("expected conflicts resolved, got %v", result.Conflicts)
	}
	plan, _ := plnr.GetPlan(planID)
	for _, item := range plan.Items {
		if item.ID == "item-hotel" && item.OrderID == "" {
			t.Fatal("confirmed hotel order must be kept during reschedule")
		}
	}

	if _, err := plnr.Reschedule(planID, "item-hotel", "ld-hotel-01-s2"); err == nil {
		t.Fatal("rescheduling a confirmed item must be rejected")
	}
}

func TestConflictDetection(t *testing.T) {
	plnr, _ := newTestPlanner(t)
	result, err := plnr.Reschedule(planID, "item-train", "tr-train-01-s2")
	if err != nil {
		t.Fatalf("reschedule: %v", err)
	}
	if len(result.Conflicts) == 0 {
		t.Fatal("later train should conflict with hotel check-in dependency")
	}
}

func TestCancellationFeeRule(t *testing.T) {
	plnr, mock := newTestPlanner(t)
	order, err := plnr.ConfirmItem(planID, "item-train")
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}

	// 免费窗口内取消：无手续费，但订单记录保留。
	freeCancel, err := plnr.CancelOrder(order.ID)
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if freeCancel.CancelFee != 0 || !freeCancel.Cancelled {
		t.Fatalf("expected free cancellation, got %+v", freeCancel)
	}

	// 重新确认后把时钟推到免费窗口之外，应按规则计费。
	order2, err := plnr.ConfirmItem(planID, "item-train")
	if err != nil {
		t.Fatalf("reconfirm: %v", err)
	}
	mock.AdvanceClock(72 * time.Hour)
	paidCancel, err := plnr.CancelOrder(order2.ID)
	if err != nil {
		t.Fatalf("paid cancel: %v", err)
	}
	want := order2.Price * order2.CancellationRule.FeeRate
	if paidCancel.CancelFee != want {
		t.Fatalf("fee = %v, want %v", paidCancel.CancelFee, want)
	}
	orders := plnr.Orders()
	if len(orders) != 2 {
		t.Fatalf("both cancelled orders must be retained, got %d", len(orders))
	}
	for _, o := range orders {
		if !o.Cancelled {
			t.Fatalf("order %s should be cancelled", o.ID)
		}
	}
}

func TestExpiredEntriesRecorded(t *testing.T) {
	plnr, mock := newTestPlanner(t)
	mock.AdvanceClock(72 * time.Hour)
	plnr.RefreshAll()
	entries := plnr.ExpiredEntries()
	if len(entries) == 0 {
		t.Fatal("expected expired entries after clock advance")
	}
	for _, entry := range entries {
		if len(entry.Reasons) == 0 {
			t.Fatalf("expired entry without reasons: %+v", entry)
		}
	}
}

func TestPersistenceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	mock := mocksvc.New(base)
	st, err := store.New(dir)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	plnr, err := planner.New(mock, st)
	if err != nil {
		t.Fatalf("planner: %v", err)
	}
	if err := seed.EnsureDefaultPlan(plnr, mock); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := plnr.ConfirmItem(planID, "item-train"); err != nil {
		t.Fatalf("confirm: %v", err)
	}

	// 用同一目录重建引擎，订单与方案应从 JSON 恢复。
	plnr2, err := planner.New(mock, st)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(plnr2.Orders()) != 1 {
		t.Fatalf("expected 1 persisted order, got %d", len(plnr2.Orders()))
	}
	plan, ok := plnr2.GetPlan(planID)
	if !ok || len(plan.Items) != 4 {
		t.Fatalf("plan not restored correctly: %+v", plan)
	}
}
