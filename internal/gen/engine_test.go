package gen

import (
	"testing"
)

func floatPtr(v float64) *float64 { return &v }

func newEngine(t *testing.T) *Engine {
	t.Helper()
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return NewEngine(s)
}

func sampleContract() *Contract {
	return &Contract{
		ID:               "c1",
		Method:           "POST",
		Path:             "/api/users",
		Framework:        "go test",
		FrameworkVersion: "go1.24",
		Fields: []ContractField{
			{Name: "name", Type: "string", Required: true},
			{Name: "age", Type: "number", Required: true, Bound: FieldBound{Min: floatPtr(0), Max: floatPtr(150)}},
		},
	}
}

func TestGenerateDedupsOnRerun(t *testing.T) {
	e := newEngine(t)
	if _, _, err := e.UpsertContract(sampleContract()); err != nil {
		t.Fatal(err)
	}
	first, err := e.Generate("c1")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Created) == 0 {
		t.Fatal("expected cases to be created")
	}
	second, err := e.Generate("c1")
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Created) != 0 {
		t.Fatalf("rerun created %d cases, want 0", len(second.Created))
	}
	if second.Deduped != len(first.Created) {
		t.Fatalf("deduped %d, want %d", second.Deduped, len(first.Created))
	}
}

func TestContractChangeMarksOnlyRelatedStale(t *testing.T) {
	e := newEngine(t)
	c1 := sampleContract()
	c2 := sampleContract()
	c2.ID = "c2"
	c2.Path = "/api/orders"
	for _, c := range []*Contract{c1, c2} {
		if _, _, err := e.UpsertContract(c); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Generate(c.ID); err != nil {
			t.Fatal(err)
		}
	}
	changed := sampleContract()
	changed.Fields = append(changed.Fields, ContractField{Name: "email", Type: "string"})
	stale, didChange, err := e.UpsertContract(changed)
	if err != nil {
		t.Fatal(err)
	}
	if !didChange || stale == 0 {
		t.Fatalf("expected stale marking, got stale=%d changed=%v", stale, didChange)
	}
	for _, tc := range e.Store.Cases {
		if tc.ContractID == "c1" && tc.Status != StatusStale {
			t.Fatalf("c1 case %s not stale: %s", tc.ID, tc.Status)
		}
		if tc.ContractID == "c2" && tc.Status != StatusActive {
			t.Fatalf("unrelated c2 case %s marked %s", tc.ID, tc.Status)
		}
	}
}

func TestPartialFailureRetryable(t *testing.T) {
	e := newEngine(t)
	c := sampleContract()
	c.MockFlaky = true
	if _, _, err := e.UpsertContract(c); err != nil {
		t.Fatal(err)
	}
	first, err := e.Generate("c1")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Failed) == 0 {
		t.Fatal("expected boundary candidates to fail on first attempt")
	}
	if len(first.Created) == 0 {
		t.Fatal("expected normal/exception candidates to succeed")
	}
	second, err := e.Generate("c1")
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Failed) != 0 {
		t.Fatalf("retry still failing: %v", second.Failed)
	}
	if len(second.Retried) != len(first.Failed) {
		t.Fatalf("retried %d, want %d", len(second.Retried), len(first.Failed))
	}
	for _, id := range second.Retried {
		if e.Store.Cases[id].Status != StatusActive {
			t.Fatalf("case %s not active after retry", id)
		}
	}
}

func TestManualEditSurvivesRerun(t *testing.T) {
	e := newEngine(t)
	if _, _, err := e.UpsertContract(sampleContract()); err != nil {
		t.Fatal(err)
	}
	res, err := e.Generate("c1")
	if err != nil {
		t.Fatal(err)
	}
	id := res.Created[0]
	custom := []string{"status == 201", "custom assertion"}
	if err := e.MarkManual(id, "人工用例", custom); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Generate("c1"); err != nil {
		t.Fatal(err)
	}
	tc := e.Store.Cases[id]
	if !tc.ManualEdited || tc.Source != SourceManual {
		t.Fatal("manual flags lost after rerun")
	}
	if len(tc.Assertions) != 2 || tc.Assertions[1] != "custom assertion" {
		t.Fatalf("manual assertions overwritten: %v", tc.Assertions)
	}
	if tc.Title != "人工用例" {
		t.Fatalf("manual title overwritten: %q", tc.Title)
	}
}

func TestUncoveredFieldNotPassed(t *testing.T) {
	e := newEngine(t)
	c := sampleContract()
	c.Fields = append(c.Fields, ContractField{Name: "nickname", Type: "string"})
	if _, _, err := e.UpsertContract(c); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Generate("c1"); err != nil {
		t.Fatal(err)
	}
	cov := Coverage(e.Store, e.Store.Contracts["c1"], 0)
	if cov.FullyCovered {
		t.Fatal("uncovered optional field counted as passed")
	}
	found := false
	for _, f := range cov.Fields {
		if f.Field == "nickname" {
			found = true
			if f.Covered {
				t.Fatal("nickname has no candidate but is covered")
			}
		}
	}
	if !found {
		t.Fatal("nickname missing from coverage report")
	}
}

func TestStaleCasesExcludedFromCoverage(t *testing.T) {
	e := newEngine(t)
	if _, _, err := e.UpsertContract(sampleContract()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Generate("c1"); err != nil {
		t.Fatal(err)
	}
	changed := sampleContract()
	changed.Fields[1].Bound.Max = floatPtr(120)
	if _, _, err := e.UpsertContract(changed); err != nil {
		t.Fatal(err)
	}
	cov := Coverage(e.Store, e.Store.Contracts["c1"], 0)
	if cov.CoveredCount != 0 || cov.FullyCovered {
		t.Fatalf("stale cases still counted: covered %d/%d", cov.CoveredCount, cov.TotalCount)
	}
	if cov.StaleCases == 0 {
		t.Fatal("expected stale cases in report")
	}
}

func TestRegenerateRevivesStaleCases(t *testing.T) {
	e := newEngine(t)
	if _, _, err := e.UpsertContract(sampleContract()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Generate("c1"); err != nil {
		t.Fatal(err)
	}
	changed := sampleContract()
	changed.Fields[1].Bound.Max = floatPtr(120)
	if _, _, err := e.UpsertContract(changed); err != nil {
		t.Fatal(err)
	}
	res, err := e.Generate("c1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Revived) == 0 {
		t.Fatal("expected identical stale cases to be revived")
	}
	if len(res.Created) != 1 {
		t.Fatalf("only the new max-boundary case should be created, got %d", len(res.Created))
	}
	cov := Coverage(e.Store, e.Store.Contracts["c1"], 0)
	if !cov.FullyCovered {
		t.Fatalf("coverage not restored after revive: %d/%d", cov.CoveredCount, cov.TotalCount)
	}
	for _, id := range res.Revived {
		tc := e.Store.Cases[id]
		if tc.Status != StatusActive || tc.ContractSnapshot != Snapshot(e.Store.Contracts["c1"]) {
			t.Fatalf("case %s not rebound to new snapshot", id)
		}
	}
}
