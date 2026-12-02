package engine

import (
	"testing"

	"configregression/internal/fixture"
	"configregression/internal/manifest"
	"configregression/internal/mock"
)

func testEngine(profile mock.Profile) *Engine {
	return New(mock.NewLocalMock([]mock.Profile{profile}))
}

func candidate(base *manifest.Manifest) *manifest.Manifest {
	return fixture.Candidate(base, "m-test", "candidate retrieval", "candidate prompt")
}

func TestGateOutcomes(t *testing.T) {
	cases := []struct {
		name        string
		scenario    string
		samples     int
		base        float64
		cand        float64
		lock        int
		wantVerdict string
		wantReason  string
	}{
		{
			name:     "significant regression fails",
			scenario: "reg", samples: fixture.FullSampleCount,
			base: 0.08, cand: 0.24,
			wantVerdict: VerdictFail, wantReason: ReasonSignificantRegression,
		},
		{
			name:     "significant improvement passes",
			scenario: "pass", samples: fixture.FullSampleCount,
			base: 0.24, cand: 0.08,
			wantVerdict: VerdictPass, wantReason: ReasonNonInferior,
		},
		{
			name:     "noise never passes",
			scenario: "noise", samples: fixture.FullSampleCount,
			base: 0.15, cand: 0.15, lock: 36,
			wantVerdict: VerdictInconclusive, wantReason: ReasonStatisticalNoise,
		},
		{
			name:     "insufficient samples never passes",
			scenario: "cold", samples: fixture.TinySampleCount,
			base: 0.10, cand: 0.10, lock: 4,
			wantVerdict: VerdictInconclusive, wantReason: ReasonInsufficientSamples,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			profile := mock.Profile{
				ScenarioID:     tc.scenario,
				BaseDefectRate: tc.base, CandidateDefectRate: tc.cand,
				NoiseSE: 0.05, LockDefectCount: tc.lock,
			}
			eng := testEngine(profile)
			baseManifest := fixture.Baseline(tc.scenario, tc.samples)
			candManifest := candidate(baseManifest)

			record, err := eng.Run("run-1", 1, baseManifest, candManifest)
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if record.Verdict != tc.wantVerdict || record.Reason != tc.wantReason {
				t.Fatalf("got %s/%s, want %s/%s",
					record.Verdict, record.Reason, tc.wantVerdict, tc.wantReason)
			}
			if record.Verdict == VerdictPass && record.Status != StatusValid {
				t.Fatalf("pass run must start VALID")
			}
		})
	}
}

func TestRunRejectsMismatchedSampleSet(t *testing.T) {
	eng := testEngine(mock.Profile{ScenarioID: "s", BaseDefectRate: 0.1, CandidateDefectRate: 0.1})
	baseManifest := fixture.Baseline("s", fixture.FullSampleCount)
	candManifest := candidate(baseManifest)
	candManifest.Samples = fixture.BuildSamples("v2", fixture.FullSampleCount)

	record, err := eng.Run("run-2", 1, baseManifest, candManifest)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if record.SampleSetMatches {
		t.Fatalf("different sample set hash must be reported")
	}
}

func TestRunRejectsDifferentScenario(t *testing.T) {
	eng := testEngine(mock.Profile{ScenarioID: "a"})
	baseManifest := fixture.Baseline("a", fixture.FullSampleCount)
	candManifest := candidate(baseManifest)
	candManifest.ScenarioID = "b"
	if _, err := eng.Run("run-3", 1, baseManifest, candManifest); err == nil {
		t.Fatalf("expected error for mismatched scenarios")
	}
}

func TestFailedSamplesCaptured(t *testing.T) {
	eng := testEngine(mock.Profile{
		ScenarioID: "fx", BaseDefectRate: 0.05, CandidateDefectRate: 0.30,
	})
	baseManifest := fixture.Baseline("fx", fixture.FullSampleCount)
	record, err := eng.Run("run-4", 1, baseManifest, candidate(baseManifest))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(record.FailedSamples) == 0 {
		t.Fatalf("expected failing samples to be recorded")
	}
	for _, failure := range record.FailedSamples {
		if failure.SampleID == "" || failure.Input == "" {
			t.Fatalf("failure record missing context: %+v", failure)
		}
	}
}

func TestDeterministicScoring(t *testing.T) {
	profile := mock.Profile{ScenarioID: "det", BaseDefectRate: 0.12, CandidateDefectRate: 0.18}
	baseManifest := fixture.Baseline("det", fixture.FullSampleCount)
	first, err := testEngine(profile).Run("a", 1, baseManifest, candidate(baseManifest))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	second, err := testEngine(profile).Run("b", 1, baseManifest, candidate(baseManifest))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if first.Candidate.DefectRate != second.Candidate.DefectRate ||
		first.Baseline.DefectRate != second.Baseline.DefectRate {
		t.Fatalf("local mock scoring must be deterministic across runs")
	}
}
