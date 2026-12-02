package runbook

import (
	"os"
	"path/filepath"
	"testing"
)

func setupEnv(t *testing.T) (*Engine, *Store) {
	t.Helper()
	dir := t.TempDir()
	mockDir := filepath.Join(dir, "mock")
	if err := os.MkdirAll(mockDir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(mockDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("checks.json", `[{"id":"c1","title":"t","command":"x","expect":"y"}]`)
	write("incidents.json", `[]`)
	write("permissions.json", `{"permissions":["deploy"]}`)

	store := NewStore(dir)
	rb := &Runbook{
		Service: "svc",
		Steps: []Step{
			{ID: "s1", Preconditions: []CheckRef{{ID: "c1", Required: true}},
				Command: Command{Name: "a", RequiredPermission: "deploy", MinVersion: "v1.0.0"}},
			{ID: "s2", Preconditions: []CheckRef{{ID: "c1"}},
				Command: Command{Name: "b", RequiredPermission: "deploy", MaxVersion: "v2.0.0"}},
		},
		RollbackOrder: []string{"s2", "s1"},
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "runbook.json"))
	_ = raw
	if err := store.save("runbook.json", rb); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveService(&ServiceState{Service: "svc", Version: "v1.5.0"}); err != nil {
		t.Fatal(err)
	}
	return NewEngine(store, NewMock(mockDir)), store
}

func TestValidateOK(t *testing.T) {
	e, store := setupEnv(t)
	rb, _ := store.LoadRunbook()
	rep, err := e.Validate(rb, "v1.5.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.PrecheckIssues) != 0 || len(rep.PermissionIssues) != 0 || len(rep.RollbackIssues) != 0 {
		t.Fatalf("期望全部通过: %+v", rep)
	}
}

func TestValidateBadRollbackOrder(t *testing.T) {
	e, store := setupEnv(t)
	rb, _ := store.LoadRunbook()
	rb.RollbackOrder = []string{"s1", "s2"}
	rep, err := e.Validate(rb, "v1.5.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.RollbackIssues) == 0 {
		t.Fatal("回滚顺序错误应被检出")
	}
}

func TestVersionChangeBlocksRelease(t *testing.T) {
	e, store := setupEnv(t)
	rb, _ := store.LoadRunbook()
	st, err := e.RevalidateForVersion(rb, "v2.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if !st.Blocked {
		t.Fatal("s2 超过 maxVersion，应阻断发布")
	}
	if len(st.InvalidSteps) != 1 || st.InvalidSteps[0].StepID != "s2" {
		t.Fatalf("失效步骤不符: %+v", st.InvalidSteps)
	}
	allowed, reasons, err := e.ReleaseAllowed()
	if err != nil {
		t.Fatal(err)
	}
	if allowed || len(reasons) == 0 {
		t.Fatal("发布门禁应阻断")
	}
}

func TestReplacementUnblocks(t *testing.T) {
	e, store := setupEnv(t)
	rb, _ := store.LoadRunbook()
	if _, err := e.RevalidateForVersion(rb, "v2.1.0"); err != nil {
		t.Fatal(err)
	}
	svc, _ := store.LoadService()
	svc.Version = "v2.1.0"
	if err := store.SaveService(svc); err != nil {
		t.Fatal(err)
	}
	st, err := e.ApplyReplacement(Replacement{
		StepID:     "s2",
		OldCommand: "b",
		NewCommand: Command{Name: "b2", RequiredPermission: "deploy"},
		Operator:   "op",
		Reason:     "manual fix",
	})
	if err != nil {
		t.Fatal(err)
	}
	if st.Blocked {
		t.Fatal("人工替换后应解除阻断")
	}
	if len(st.Replacements) != 1 {
		t.Fatal("应保留人工替换记录")
	}
	allowed, _, err := e.ReleaseAllowed()
	if err != nil {
		t.Fatal(err)
	}
	if !allowed {
		t.Fatal("替换后发布应放行")
	}
}

func TestReplacementRejectsBadPermission(t *testing.T) {
	e, store := setupEnv(t)
	rb, _ := store.LoadRunbook()
	if _, err := e.RevalidateForVersion(rb, "v2.1.0"); err != nil {
		t.Fatal(err)
	}
	svc, _ := store.LoadService()
	svc.Version = "v2.1.0"
	_ = store.SaveService(svc)
	_, err := e.ApplyReplacement(Replacement{
		StepID:     "s2",
		NewCommand: Command{Name: "x", RequiredPermission: "root"},
		Operator:   "op",
	})
	if err == nil {
		t.Fatal("未授权权限应被拒绝")
	}
}

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.0.0", "v1.0.0", 0},
		{"v1.2.0", "v1.10.0", -1},
		{"v2.0.1", "v2.0.0", 1},
		{"2.0", "v2.0.0", 0},
	}
	for _, c := range cases {
		if got := compareVersion(c.a, c.b); got != c.want {
			t.Errorf("compareVersion(%s,%s)=%d, want %d", c.a, c.b, got, c.want)
		}
	}
}
