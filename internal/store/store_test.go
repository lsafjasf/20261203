package store

import (
	"errors"
	"testing"

	"configregression/internal/engine"
	"configregression/internal/fixture"
	"configregression/internal/mock"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	return st
}

func runOnce(t *testing.T, st *Store, scenario string, runID string, epoch, samples int,
	base, cand float64) *engine.RunRecord {
	t.Helper()
	profile := mock.Profile{ScenarioID: scenario, BaseDefectRate: base, CandidateDefectRate: cand}
	eng := engine.New(mock.NewLocalMock([]mock.Profile{profile}))
	baseManifest := fixture.Baseline(scenario, samples)
	candidate := fixture.Candidate(baseManifest, "m-cand", "cand retrieval", "cand prompt")
	record, err := eng.Run(runID, epoch, baseManifest, candidate)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if err := st.SaveRun(record); err != nil {
		t.Fatalf("save run: %v", err)
	}
	if _, err := st.SaveManifest(candidate); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	return record
}

func TestReuseWithinSameEpoch(t *testing.T) {
	st := newTestStore(t)
	record := runOnce(t, st, fixture.ScenarioSearch, "run-1", 1,
		fixture.FullSampleCount, 0.24, 0.08)
	if record.Verdict != engine.VerdictPass {
		t.Fatalf("expected pass setup, got %s", record.Verdict)
	}
	reused, err := st.ReusableRun(fixture.ScenarioSearch, record.CandidateFingerprint)
	if err != nil {
		t.Fatalf("reuse valid run: %v", err)
	}
	if reused.ID != record.ID {
		t.Fatalf("reused wrong run: %s", reused.ID)
	}
}

func TestRollbackInvalidatesAndBlocksReuse(t *testing.T) {
	st := newTestStore(t)
	record := runOnce(t, st, fixture.ScenarioSearch, "run-1", 1,
		fixture.FullSampleCount, 0.24, 0.08)
	fingerprint := record.CandidateFingerprint

	point, err := st.CreateRollbackPoint(fixture.ScenarioSearch, fingerprint,
		"point", 0, []string{fixture.ScenarioSearch})
	if err != nil {
		t.Fatalf("rollback point: %v", err)
	}
	if _, err := st.Rollback(point.ID); err != nil {
		t.Fatalf("rollback: %v", err)
	}

	stored, err := st.GetRun(record.ID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if stored.Status != engine.StatusInvalidated {
		t.Fatalf("run must be INVALIDATED after rollback, got %s", stored.Status)
	}
	// The on-disk verdict itself is immutable even though status flipped.
	if stored.Verdict != engine.VerdictPass {
		t.Fatalf("historical verdict must not be rewritten, got %s", stored.Verdict)
	}

	if _, err := st.ReusableRun(fixture.ScenarioSearch, fingerprint); !errors.Is(err, ErrNoReusableRun) {
		t.Fatalf("expected ErrNoReusableRun after rollback, got %v", err)
	}

	epoch, _ := st.CurrentEpoch()
	if epoch != 2 {
		t.Fatalf("epoch must advance to 2, got %d", epoch)
	}

	// Publishing with the stale run must be rejected.
	if _, err := st.Publish(fixture.ScenarioSearch, fingerprint, record.ID, false); !errors.Is(err, ErrRunInvalidated) {
		t.Fatalf("expected stale publish rejection, got %v", err)
	}
}

func TestFreshRunAfterRollbackCanPublish(t *testing.T) {
	st := newTestStore(t)
	old := runOnce(t, st, fixture.ScenarioSearch, "run-old", 1,
		fixture.FullSampleCount, 0.24, 0.08)
	point, _ := st.CreateRollbackPoint(fixture.ScenarioSearch, old.CandidateFingerprint,
		"point", 0, []string{fixture.ScenarioSearch})
	if _, err := st.Rollback(point.ID); err != nil {
		t.Fatalf("rollback: %v", err)
	}

	epoch, _ := st.CurrentEpoch()
	fresh := runOnce(t, st, fixture.ScenarioSearch, "run-new", epoch,
		fixture.FullSampleCount, 0.24, 0.08)
	release, err := st.Publish(fixture.ScenarioSearch, fresh.CandidateFingerprint, fresh.ID, false)
	if err != nil {
		t.Fatalf("publish fresh run: %v", err)
	}
	if !release.Active || release.Epoch != epoch {
		t.Fatalf("release should be active in epoch %d", epoch)
	}

	// Same fingerprint now has a current-epoch valid run to reuse.
	reused, err := st.ReusableRun(fixture.ScenarioSearch, fresh.CandidateFingerprint)
	if err != nil || reused.ID != fresh.ID {
		t.Fatalf("expected fresh run reusable, got %v", err)
	}
}

func TestThresholdChangeKeepsOldVerdictImmutable(t *testing.T) {
	st := newTestStore(t)
	profile := mock.Profile{ScenarioID: fixture.ScenarioThreshold, BaseDefectRate: 0.12, CandidateDefectRate: 0.16}
	eng := engine.New(mock.NewLocalMock([]mock.Profile{profile}))

	baseManifest := fixture.Baseline(fixture.ScenarioThreshold, fixture.FullSampleCount)
	first, err := eng.Run("run-v1", 1, baseManifest, fixture.Candidate(baseManifest, "m", "r", "p"))
	if err != nil {
		t.Fatalf("run v1: %v", err)
	}
	if err := st.SaveRun(first); err != nil {
		t.Fatalf("save: %v", err)
	}

	// Tighten the threshold: old run file must retain its original verdict.
	tightened := fixture.Candidate(baseManifest, "m", "r", "p")
	tightened.Threshold.PassVersion = 2
	tightened.Threshold.MaxDefectDelta = 0.01
	second, err := eng.Run("run-v2", 1, baseManifest, tightened)
	if err != nil {
		t.Fatalf("run v2: %v", err)
	}
	if err := st.SaveRun(second); err != nil {
		t.Fatalf("save: %v", err)
	}

	storedFirst, _ := st.GetRun("run-v1")
	if storedFirst.Threshold.PassVersion != 1 || storedFirst.Verdict != first.Verdict {
		t.Fatalf("old run verdict/threshold mutated: %+v", storedFirst.Threshold)
	}
	if second.Threshold.PassVersion != 2 {
		t.Fatalf("new run must use threshold v2")
	}
}
