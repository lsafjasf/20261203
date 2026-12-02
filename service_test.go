package main

import "testing"

func newTestService(t *testing.T) *Service {
	t.Helper()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	return NewService(store)
}

func TestCreateReviewBindsSnapshot(t *testing.T) {
	svc := newTestService(t)
	r, err := svc.CreateReview("SELECT * FROM orders WHERE status = 1")
	if err != nil {
		t.Fatal(err)
	}
	if r.SchemaVersion["orders"] != 1 || r.IndexVersion["orders"] != 1 {
		t.Errorf("未绑定当前版本: %+v %+v", r.SchemaVersion, r.IndexVersion)
	}
	if r.AffectedRows <= 0 {
		t.Error("影响行规模应大于 0")
	}
	if len(r.Risks) == 0 {
		t.Error("应识别出风险")
	}
	snaps := svc.Snapshots()
	if len(snaps) != 1 || snaps[0].ID != r.SnapshotID {
		t.Error("查询快照未写入")
	}
}

func TestSchemaChangeReopensOnlyAffected(t *testing.T) {
	svc := newTestService(t)
	r1, _ := svc.CreateReview("SELECT * FROM orders WHERE status = 1")
	r2, _ := svc.CreateReview("SELECT id FROM items WHERE id = 5 LIMIT 10")

	diffs, err := svc.ApplySchemaChange("orders", "index")
	if err != nil {
		t.Fatal(err)
	}
	if len(diffs) != 1 || diffs[0].ReviewID != r1.ID {
		t.Fatalf("只应重开 orders 相关评审: %+v", diffs)
	}
	for _, v := range svc.ListReviews() {
		switch v.ID {
		case r1.ID:
			if v.Status != StatusReopened || v.IndexVersion["orders"] != 2 {
				t.Errorf("r1 应被重开并绑定索引 v2: %s %+v", v.Status, v.IndexVersion)
			}
		case r2.ID:
			if v.Status != StatusOpen || v.Version != 1 {
				t.Errorf("r2 不应受影响: %s v%d", v.Status, v.Version)
			}
		}
	}
}

func TestConcurrentConfirmationsKeepOperatorsAndConflicts(t *testing.T) {
	svc := newTestService(t)
	r, _ := svc.CreateReview("SELECT * FROM orders WHERE status = 1")
	riskID := r.Risks[0].ID

	if _, err := svc.Confirm(riskID, "alice", DecisionAccept, "", 1); err != nil {
		t.Fatal(err)
	}
	c2, err := svc.Confirm(riskID, "bob", DecisionDismiss, "误报", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !c2.Conflict {
		t.Error("bob 的相反决策应标记冲突")
	}
	var found []Confirmation
	for _, v := range svc.ListReviews() {
		for _, rv := range v.RiskViews {
			found = append(found, rv.Confirmations...)
		}
	}
	if len(found) != 2 {
		t.Fatalf("两条并发确认都应保留, got %d", len(found))
	}
	ops := map[string]bool{}
	for _, c := range found {
		ops[c.Operator] = c.Conflict
	}
	if !ops["alice"] || !ops["bob"] {
		t.Errorf("双方都应标记冲突并保留操作者: %+v", ops)
	}
}

func TestConfirmedItemsSurviveReopen(t *testing.T) {
	svc := newTestService(t)
	r, _ := svc.CreateReview("SELECT id FROM items WHERE id = 5 LIMIT 10")
	// items 索引 v1 时仍有 FULL_SCAN 风险；先确认它。
	var fullScan *Risk
	for i := range r.Risks {
		if r.Risks[i].Code == "FULL_SCAN" {
			fullScan = &r.Risks[i]
		}
	}
	if fullScan == nil {
		t.Skip("该语句无 FULL_SCAN 风险")
	}
	if _, err := svc.Confirm(fullScan.ID, "alice", DecisionAccept, "", 1); err != nil {
		t.Fatal(err)
	}
	// 表结构变更（不影响索引命中），FULL_SCAN 风险仍存在，确认应迁移且保持有效。
	if _, err := svc.ApplySchemaChange("items", "schema"); err != nil {
		t.Fatal(err)
	}
	var migrated *Confirmation
	for _, v := range svc.ListReviews() {
		for _, rv := range v.RiskViews {
			for _, c := range rv.Confirmations {
				migrated = &c
			}
		}
	}
	if migrated == nil {
		t.Fatal("确认项被清除")
	}
	if migrated.Stale || migrated.Operator != "alice" {
		t.Errorf("确认应保持有效且保留操作者: %+v", migrated)
	}
}

func TestStaleConfirmationWhenRiskDisappears(t *testing.T) {
	svc := newTestService(t)
	r, _ := svc.CreateReview("SELECT * FROM orders WHERE status = 1")
	var fullScanID string
	for _, risk := range r.Risks {
		if risk.Code == "FULL_SCAN" {
			fullScanID = risk.ID
		}
	}
	if _, err := svc.Confirm(fullScanID, "alice", DecisionAccept, "", 1); err != nil {
		t.Fatal(err)
	}
	// 索引升级到 v2 后 FULL_SCAN 消失，确认应标记 stale 并随旧风险归档保留。
	if _, err := svc.ApplySchemaChange("orders", "index"); err != nil {
		t.Fatal(err)
	}
	archived := svc.ArchivedRisks()
	if len(archived) == 0 {
		t.Fatal("旧风险应归档保留")
	}
	found := false
	for _, rv := range archived {
		for _, c := range rv.Confirmations {
			if c.Operator == "alice" && c.Stale {
				found = true
			}
		}
	}
	if !found {
		t.Error("消失风险上的确认应保留并标记 stale")
	}
}
