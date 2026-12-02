package main

import (
	"errors"
	"testing"
)

func TestPlatformBaselineDeleteIsBlocked(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	_, _, err = store.DeleteRule("PLT-BASE-001", "admin", "attempt delete")
	if !errors.Is(err, ErrProtectedRule) {
		t.Fatalf("DeleteRule error = %v, want ErrProtectedRule", err)
	}
	if _, ok := store.RuleByID("PLT-BASE-001"); !ok {
		t.Fatal("platform baseline rule disappeared after blocked delete")
	}
}

func TestTenantRuleChangesAreVersionedAndPersisted(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	initialRecords := len(store.VersionRecords())

	rule, created, err := store.CreateRule("admin", CreateRuleRequest{
		ID:        "TN-TEST-VERSION-001",
		Layer:     LayerTenant,
		Name:      "测试租户规则",
		Statement: "用于验证版本记录的临时规则。",
		Actions:   []string{"model_response"},
		Effect:    EffectAllow,
		Reason:    "单元测试创建",
	})
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}
	if created.Action != "create" || created.RuleID != rule.ID || created.Checksum == "" {
		t.Fatalf("unexpected create record: %+v", created)
	}

	disabled := false
	updated, updatedRecord, err := store.UpdateRule(rule.ID, RuleMutation{
		Enabled: &disabled,
		Reason:  "单元测试停用",
		Actor:   "admin",
	})
	if err != nil {
		t.Fatalf("UpdateRule: %v", err)
	}
	if updated.Enabled {
		t.Fatal("rule should be disabled")
	}
	if updatedRecord.Action != "update" || updatedRecord.Before == nil || updatedRecord.After == nil {
		t.Fatalf("update record should retain before/after: %+v", updatedRecord)
	}

	deleted, deletedRecord, err := store.DeleteRule(rule.ID, "admin", "单元测试删除")
	if err != nil {
		t.Fatalf("DeleteRule: %v", err)
	}
	if deleted.ID != rule.ID || deletedRecord.Action != "delete" || deletedRecord.Before == nil {
		t.Fatalf("unexpected delete record: %+v", deletedRecord)
	}

	if records := store.VersionRecords(); len(records) != initialRecords+3 {
		t.Fatalf("version records = %d, want %d", len(records), initialRecords+3)
	}

	reloaded, err := NewStore(dir)
	if err != nil {
		t.Fatalf("reload NewStore: %v", err)
	}
	if _, ok := reloaded.RuleByID(rule.ID); ok {
		t.Fatal("deleted rule should remain absent after JSON reload")
	}
	records := reloaded.VersionRecords()
	last := records[len(records)-1]
	if last.Action != "delete" || last.RuleID != rule.ID {
		t.Fatalf("last persisted record = %+v, want delete for %s", last, rule.ID)
	}
	if _, ok := reloaded.RuleByID("PLT-BASE-001"); !ok {
		t.Fatal("platform baseline must survive reload")
	}
}

func TestCreatePlatformRuleRejected(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	_, _, err = store.CreateRule("admin", CreateRuleRequest{
		ID: "PLT-EVIL-001", Layer: LayerPlatform, Name: "试图新增平台规则",
		Statement: "不应通过管理员 API 创建", Actions: []string{"x"}, Effect: EffectAllow, Reason: "test",
	})
	if !errors.Is(err, ErrUnsupportedLayer) {
		t.Fatalf("CreateRule error = %v, want ErrUnsupportedLayer", err)
	}
}
