package store

import (
	"testing"

	"metricqa/internal/domain"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	return New(t.TempDir(), SeedData{})
}

func analyst() *domain.User {
	return &domain.User{ID: "u1", TenantID: "retail", Permissions: []string{domain.PermRead}}
}

func admin() *domain.User {
	return &domain.User{ID: "u2", TenantID: "retail", Permissions: []string{domain.PermRead, domain.PermAdmin}}
}

func TestSnapshotLockedByTenantAndPermission(t *testing.T) {
	st := newTestStore(t)
	user := analyst()

	first, err := st.Snapshot(user)
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.Snapshot(user)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("同租户同权限应复用同一快照，得到 %s 与 %s", first.ID, second.ID)
	}

	otherTenant := &domain.User{ID: "u3", TenantID: "consumer-finance", Permissions: []string{domain.PermRead}}
	if _, err := st.CheckSnapshot(otherTenant, first.ID); err == nil {
		t.Fatal("跨租户访问快照必须被拒绝")
	}

	promoted := admin()
	promoted.ID = user.ID
	if _, err := st.CheckSnapshot(promoted, first.ID); err == nil {
		t.Fatal("权限变化后旧快照必须失效")
	}
}

func TestNoCrossTenantMetricAccess(t *testing.T) {
	st := newTestStore(t)
	snap, _ := st.Snapshot(analyst())
	if _, err := st.MetricFromSnapshot(snap, "npl_ratio"); err == nil {
		t.Fatal("零售租户快照中不应能取到消金指标")
	}
}

func TestRollbackMarksOnlyRelatedAnswersStale(t *testing.T) {
	st := newTestStore(t)
	user := admin()
	snap, _ := st.Snapshot(user)

	gmvMetric, _ := st.MetricFromSnapshot(snap, "gmv")
	arpuMetric, _ := st.MetricFromSnapshot(snap, "arpu")
	gmvAnswer := sampleAnswer(user, snap, gmvMetric.ID)
	arpuAnswer := sampleAnswer(user, snap, arpuMetric.ID)
	if err := st.SaveAnswer(gmvAnswer); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveAnswer(arpuAnswer); err != nil {
		t.Fatal(err)
	}

	if _, err := st.Rollback(user, "gmv", "gmv-v2"); err != nil {
		t.Fatal(err)
	}
	history, err := st.History(user)
	if err != nil {
		t.Fatal(err)
	}
	staleByMetric := map[string]bool{}
	for _, answer := range history {
		staleByMetric[answer.MetricID] = answer.Stale
	}
	if !staleByMetric["gmv"] {
		t.Fatal("回滚后 gmv 历史答案必须标记过期")
	}
	if staleByMetric["arpu"] {
		t.Fatal("回滚 gmv 不应让 arpu 答案过期")
	}
}

func TestRecalcAffectsOnlyDependencyClosure(t *testing.T) {
	st := newTestStore(t)
	user := admin()
	affected, err := st.Recalc(user, "gmv")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"gmv": true, "arpu": true, "refund_rate": true}
	if len(affected) != len(want) {
		t.Fatalf("受影响闭包 = %v，期望 %v", affected, want)
	}
	for _, id := range affected {
		if !want[id] {
			t.Fatalf("重算意外影响指标 %s", id)
		}
	}
}

func sampleAnswer(user *domain.User, snap *domain.Snapshot, metricID string) *domain.Answer {
	return &domain.Answer{
		ID:         "ans-" + metricID,
		TenantID:   user.TenantID,
		UserID:     user.ID,
		SnapshotID: snap.ID,
		MetricID:   metricID,
		Kind:       "ask",
		CreatedAt:  "2026-12-03T00:00:00Z",
	}
}
