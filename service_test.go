package main

import (
	"testing"
	"time"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	return NewService(NewStore(t.TempDir()))
}

func addRule(t *testing.T, svc *Service, name string, prio int, regions []string, start, end time.Time) *Rule {
	t.Helper()
	r, err := svc.AddRule(&Rule{
		Name: name, Priority: prio, Regions: regions,
		Start: start, End: end,
		Discount: Discount{Kind: "percent", Value: 90},
	})
	if err != nil {
		t.Fatalf("AddRule: %v", err)
	}
	return r
}

func dayRange(off1, off2 int) (time.Time, time.Time) {
	day := 24 * time.Hour
	now := time.Now().Truncate(day)
	return now.Add(time.Duration(off1) * day), now.Add(time.Duration(off2) * day)
}

func TestExplanationCombinesPriorityRegionPeriod(t *testing.T) {
	svc := newTestService(t)
	s1, e1 := dayRange(0, 10)
	addRule(t, svc, "高优先", 1, []string{"华东"}, s1, e1)
	low := addRule(t, svc, "低优先", 2, []string{"华东"}, s1, e1)

	exp := svc.store.Explanations[explanationID(low.ID, "华东")]
	if exp == nil {
		t.Fatal("explanation missing")
	}
	want := []string{"华东", "生效期", "优先级 2", "高优先"}
	for _, w := range want {
		if !contains(exp.Text, w) {
			t.Errorf("text %q missing %q", exp.Text, w)
		}
	}
	if exp.Example == "" {
		t.Error("mock example missing")
	}
}

func TestDeactivateMarksOnlyAffected(t *testing.T) {
	svc := newTestService(t)
	s1, e1 := dayRange(0, 10)
	a := addRule(t, svc, "A", 1, []string{"华东"}, s1, e1)
	b := addRule(t, svc, "B", 1, []string{"华南"}, s1, e1)

	if err := svc.DeactivateRule(a.ID); err != nil {
		t.Fatal(err)
	}
	if !svc.store.Explanations[explanationID(a.ID, "华东")].Affected {
		t.Error("deactivated rule explanation not marked affected")
	}
	if svc.store.Explanations[explanationID(b.ID, "华南")].Affected {
		t.Error("unrelated explanation wrongly marked affected")
	}
}

func TestPeriodChangeMarksAffected(t *testing.T) {
	svc := newTestService(t)
	s1, e1 := dayRange(0, 10)
	r := addRule(t, svc, "A", 1, []string{"华东"}, s1, e1)
	ns, ne := dayRange(1, 5)
	if err := svc.ChangePeriod(r.ID, ns, ne); err != nil {
		t.Fatal(err)
	}
	if !svc.store.Explanations[explanationID(r.ID, "华东")].Affected {
		t.Error("period change did not mark explanation affected")
	}
}

func TestManualEditSurvivesRecompute(t *testing.T) {
	svc := newTestService(t)
	s1, e1 := dayRange(0, 10)
	r := addRule(t, svc, "A", 1, []string{"华东"}, s1, e1)
	id := explanationID(r.ID, "华东")

	if err := svc.EditExplanation(id, "员工手写说明"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Recompute(); err != nil {
		t.Fatal(err)
	}
	exp := svc.store.Explanations[id]
	if exp.Text != "员工手写说明" || !exp.ManualEdit {
		t.Errorf("manual edit overwritten by recompute: %+v", exp)
	}
}

func TestRevokeRestoresOldExplanation(t *testing.T) {
	svc := newTestService(t)
	s1, e1 := dayRange(0, 10)
	r := addRule(t, svc, "A", 1, []string{"华东"}, s1, e1)
	id := explanationID(r.ID, "华东")
	origText := svc.store.Explanations[id].Text

	if err := svc.DeactivateRule(r.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RevokeRule(r.ID); err != nil {
		t.Fatal(err)
	}
	exp := svc.store.Explanations[id]
	if exp.Affected {
		t.Error("revoke did not clear affected flag")
	}
	if exp.Text != origText {
		t.Errorf("revoke did not restore old text: got %q want %q", exp.Text, origText)
	}
	if !svc.store.Rules[r.ID].Active {
		t.Error("revoke did not reactivate rule")
	}
}

func TestConflictsGroupedByRegion(t *testing.T) {
	svc := newTestService(t)
	s1, e1 := dayRange(0, 10)
	s2, e2 := dayRange(20, 30)
	addRule(t, svc, "A", 1, []string{"华东"}, s1, e1)
	addRule(t, svc, "B", 2, []string{"华东"}, s1, e1)
	addRule(t, svc, "C", 1, []string{"华南"}, s2, e2)

	groups := DetectConflicts(svc.store.Rules)
	if len(groups) != 1 || groups[0].Region != "华东" || len(groups[0].RuleIDs) != 2 {
		t.Fatalf("unexpected conflict groups: %+v", groups)
	}
}

func TestExceptionExplanationMocked(t *testing.T) {
	svc := newTestService(t)
	s1, e1 := dayRange(0, 10)
	r := addRule(t, svc, "A", 1, []string{"华东"}, s1, e1)
	exc, err := svc.AddException(r.ID, "华东", "虚拟充值")
	if err != nil {
		t.Fatal(err)
	}
	if exc.Explanation == "" || !contains(exc.Explanation, "虚拟充值") {
		t.Errorf("bad exception explanation: %q", exc.Explanation)
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
