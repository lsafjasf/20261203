package registry

import (
	"errors"
	"testing"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	return NewStore(t.TempDir() + "/registry.json")
}

func seedChanges() []ScanChange {
	return []ScanChange{
		{Fingerprint: "fp-a", ChangeID: "bc-a", Method: "CreateCharge", Kind: "field_removed",
			Severity: "high", Title: "amount 移除", IntroducedIn: "v2.0.0", FixedIn: "v2.0.0"},
		{Fingerprint: "fp-b", ChangeID: "bc-b", Method: "Refund", Kind: "method_removed",
			Severity: "high", Title: "Refund 移除", IntroducedIn: "v3.0.0", FixedIn: "v3.0.0"},
	}
}

func register(t *testing.T, store *Store, id, version string) {
	t.Helper()
	_, err := store.RegisterCaller(RegisterInput{
		ID: id, Name: id, Team: "t", CurrentVersion: version, ExpectedRevision: -1,
	}, []string{"v1.0.0", "v2.0.0", "v3.0.0"})
	if err != nil {
		t.Fatalf("登记 %s: %v", id, err)
	}
}

func TestRescanKeepsManualJudgment(t *testing.T) {
	store := testStore(t)
	if _, err := store.RecordScan(seedChanges()); err != nil {
		t.Fatal(err)
	}
	register(t, store, "svc-a", "v1.0.0")

	if _, err := store.ApplyJudgment(JudgmentInput{
		Fingerprint: "fp-a", FalsePositive: true,
		ResidualRisk: "该字段已通过适配层兼容", ReviewedBy: "reviewer",
	}); err != nil {
		t.Fatal(err)
	}

	// 再次扫描：模拟 mock 变化后 fp-a 仍存在、fp-b 消失。
	if _, err := store.RecordScan(seedChanges()[:1]); err != nil {
		t.Fatal(err)
	}
	reg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	jd := reg.Judgments["fp-a"]
	if jd == nil || !jd.FalsePositive || jd.ResidualRisk == "" {
		t.Fatal("人工误报判断被重新扫描覆盖")
	}
	imp := reg.Impacts["svc-a|fp-a"]
	if imp == nil || imp.Status != StatusFalsePositive {
		t.Fatalf("误报影响状态被重扫重置: %+v", imp)
	}
	stale := reg.Impacts["svc-a|fp-b"]
	if stale == nil || stale.Status != StatusStale {
		t.Fatalf("消失指纹的 open 影响应标记 stale: %+v", stale)
	}
}

func TestUpgradeRevokesOnlyMatchingImpacts(t *testing.T) {
	store := testStore(t)
	if _, err := store.RecordScan(seedChanges()); err != nil {
		t.Fatal(err)
	}
	register(t, store, "svc-a", "v1.0.0")

	// fp-a 人工误报；升级后不应被自动撤销。
	if _, err := store.ApplyJudgment(JudgmentInput{
		Fingerprint: "fp-a", FalsePositive: true, ResidualRisk: "适配层兜底",
	}); err != nil {
		t.Fatal(err)
	}

	_, result, err := store.UpgradeCaller(UpgradeInput{
		CallerID: "svc-a", NewVersion: "v2.0.0", ExpectedRevision: -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Revoked != 0 || result.SkippedManual != 1 {
		t.Fatalf("升级撤销数量错误: %+v", result)
	}
	reg, _ := store.Load()
	if reg.Impacts["svc-a|fp-a"].Status != StatusFalsePositive {
		t.Fatal("误报影响不应被升级撤销")
	}
	if reg.Impacts["svc-a|fp-b"].Status != StatusOpen {
		t.Fatal("v3 才修复的影响在升级到 v2 时必须保持 open")
	}

	// 解除误报后再次升级到 v2（同版本会被拒），直接验证 v3 撤销剩余 open 影响。
	_, result, err = store.UpgradeCaller(UpgradeInput{
		CallerID: "svc-a", NewVersion: "v3.0.0", ExpectedRevision: -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Revoked != 1 || result.SkippedManual != 1 {
		t.Fatalf("升级 v3 应只撤销 fp-b 且跳过误报: %+v", result)
	}
	if reg2, _ := store.Load(); reg2.Impacts["svc-a|fp-b"].Status != StatusResolved {
		t.Fatal("fp-b 应在升级到 v3 后撤销")
	}
}

func TestConcurrentRegisterKeepsOldValue(t *testing.T) {
	store := testStore(t)
	if _, err := store.RecordScan(seedChanges()); err != nil {
		t.Fatal(err)
	}

	first, err := store.RegisterCaller(RegisterInput{
		ID: "svc-a", CurrentVersion: "v1.0.0", ExpectedRevision: -1,
	}, []string{"v1.0.0", "v2.0.0", "v3.0.0"})
	if err != nil {
		t.Fatal(err)
	}

	// 拿着旧修订号并发登记同一 ID：必须冲突，旧版本值保留。
	_, err = store.RegisterCaller(RegisterInput{
		ID: "svc-a", Name: "覆盖者", CurrentVersion: "v3.0.0",
		ExpectedRevision: first.Revision + 100,
	}, []string{"v1.0.0", "v2.0.0", "v3.0.0"})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("期望 CAS 冲突，得到 %v", err)
	}

	// 不带 CAS 的重复登记同样拒绝并保留旧值。
	_, err = store.RegisterCaller(RegisterInput{
		ID: "svc-a", CurrentVersion: "v2.0.0", ExpectedRevision: -1,
	}, []string{"v1.0.0", "v2.0.0", "v3.0.0"})
	if !errors.Is(err, ErrAlreadyRegistered) {
		t.Fatalf("期望重复登记冲突，得到 %v", err)
	}
	reg, _ := store.Load()
	if reg.Callers["svc-a"].CurrentVersion != "v1.0.0" {
		t.Fatal("并发/重复登记覆盖了旧值")
	}
}

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.0.0", "v2.0.0", -1},
		{"v2.1.0", "v2.0.9", 1},
		{"v3.0.0", "v3.0.0", 0},
	}
	for _, tc := range cases {
		got, err := CompareVersion(tc.a, tc.b)
		if err != nil || got != tc.want {
			t.Errorf("CompareVersion(%s,%s)=%d,%v 期望 %d", tc.a, tc.b, got, err, tc.want)
		}
	}
}
