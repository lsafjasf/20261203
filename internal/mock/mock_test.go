package mock_test

import (
	"testing"

	"configregression/internal/fixture"
	"configregression/internal/mock"
)

func TestScoreDeterministicAndLocal(t *testing.T) {
	profile := mock.Profile{ScenarioID: "x", BaseDefectRate: 0.2, CandidateDefectRate: 0.3}
	m := mock.NewLocalMock([]mock.Profile{profile})
	man := fixture.Baseline("x", fixture.FullSampleCount)

	first := m.Score(man, "candidate")
	second := m.Score(man, "candidate")
	if len(first) != len(man.Samples.Cases) {
		t.Fatalf("expected one result per sample")
	}
	for index := range first {
		if first[index] != second[index] {
			t.Fatalf("scoring must be deterministic: index %d differs", index)
		}
	}
}

func TestLockDefectCount(t *testing.T) {
	const locked = 30
	m := mock.NewLocalMock([]mock.Profile{{
		ScenarioID: "lock", LockDefectCount: locked,
		BaseDefectRate: 0.5, CandidateDefectRate: 0.5,
	}})
	man := fixture.Baseline("lock", 120)
	for _, side := range []string{"baseline", "candidate"} {
		results := m.Score(man, side)
		failures := 0
		for _, result := range results {
			if !result.OK {
				failures++
			}
		}
		if failures != locked {
			t.Fatalf("side %s: got %d failures, want %d", side, failures, locked)
		}
	}
}

func TestExplainAndAttributeAreLocal(t *testing.T) {
	m := mock.NewLocalMock([]mock.Profile{{
		ScenarioID: "a", NoiseSE: 0.04,
		FluctuationDrivers: []string{"d1"},
		RootCauseHints:     []string{"h1", "h2", "h3"},
	}})
	explain := m.ExplainFluctuation("a", 0.01)
	if explain.Source != "local-mock" || !explain.WithinNoise {
		t.Fatalf("small delta must be flagged as local noise: %+v", explain)
	}

	base := fixture.Baseline("a", 50)
	candidate := fixture.Candidate(base, "m-new", "new retrieval", "new prompt")
	attribution := m.Attribute(base, candidate)
	if len(attribution) != 3 {
		t.Fatalf("expected three component attributions")
	}
	for _, item := range attribution {
		if !item.Changed {
			t.Fatalf("all demo components changed, got unchanged %s", item.Component)
		}
	}
}

func TestMissingProfileUsesDefault(t *testing.T) {
	m := mock.NewLocalMock(nil)
	explain := m.ExplainFluctuation("unknown", 0.5)
	if explain.Source != "local-mock" || explain.WithinNoise {
		t.Fatalf("default profile must still answer locally and conservatively")
	}
}
