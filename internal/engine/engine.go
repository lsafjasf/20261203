// Package engine turns two frozen manifests plus a local scorer into an
// immutable regression verdict. The gate is deliberately conservative:
// insufficient samples or noise-level movement can never produce a PASS.
package engine

import (
	"fmt"
	"math"
	"time"

	"configregression/internal/manifest"
	"configregression/internal/mock"
	"configregression/internal/stats"
)

// Verdict and reason labels emitted by the gate.
const (
	VerdictPass         = "PASS"
	VerdictFail         = "FAIL"
	VerdictInconclusive = "INCONCLUSIVE"

	ReasonSignificantRegression = "SIGNIFICANT_REGRESSION"
	ReasonAbsoluteRateExceeded  = "ABSOLUTE_DEFECT_RATE_EXCEEDED"
	ReasonInsufficientSamples   = "INSUFFICIENT_SAMPLES"
	ReasonStatisticalNoise      = "STATISTICAL_NOISE_NOT_SIGNIFICANT"
	ReasonNonInferior           = "SIGNIFICANT_NON_INFERIOR"
)

// Scorer is the local scoring capability the engine depends on.
type Scorer interface {
	Score(man *manifest.Manifest, side string) []mock.SampleResult
	ExplainFluctuation(scenarioID string, observedDelta float64) mock.FluctuationExplanation
	Attribute(base, candidate *manifest.Manifest) []mock.ComponentAttribution
}

// FailedSample records a single failing evaluation sample with both sides.
type FailedSample struct {
	SampleID       string  `json:"sampleId"`
	BaselineOK     bool    `json:"baselineOk"`
	CandidateOK    bool    `json:"candidateOk"`
	BaselineScore  float64 `json:"baselineScore"`
	CandidateScore float64 `json:"candidateScore"`
	Input          string  `json:"input"`
	Expected       string  `json:"expected"`
}

// SideStat summarizes one side of the comparison.
type SideStat struct {
	Samples     int     `json:"samples"`
	Failures    int     `json:"failures"`
	DefectRate  float64 `json:"defectRate"`
	WilsonLower float64 `json:"wilsonLower"`
	WilsonUpper float64 `json:"wilsonUpper"`
	Fingerprint string  `json:"fingerprint"`
}

// RunRecord is the immutable, JSON-serializable result of one run.
type RunRecord struct {
	ID                   string                      `json:"id"`
	ScenarioID           string                      `json:"scenarioId"`
	Epoch                int                         `json:"epoch"`
	CreatedAt            time.Time                   `json:"createdAt"`
	BaselineFingerprint  string                      `json:"baselineFingerprint"`
	CandidateFingerprint string                      `json:"candidateFingerprint"`
	SampleSetHash        string                      `json:"sampleSetHash"`
	SampleCount          int                         `json:"sampleCount"`
	SampleSetMatches     bool                        `json:"sampleSetMatches"`
	Threshold            manifest.Threshold          `json:"threshold"`
	Baseline             SideStat                    `json:"baseline"`
	Candidate            SideStat                    `json:"candidate"`
	DeltaDefectRate      float64                     `json:"deltaDefectRate"`
	Z                    float64                     `json:"z"`
	CriticalZ            float64                     `json:"criticalZ"`
	Verdict              string                      `json:"verdict"`
	Reason               string                      `json:"reason"`
	FailedSamples        []FailedSample              `json:"failedSamples"`
	Fluctuation          mock.FluctuationExplanation `json:"fluctuation"`
	Attribution          []mock.ComponentAttribution `json:"attribution"`
	Status               string                      `json:"status"`
}

const (
	StatusValid       = "VALID"
	StatusInvalidated = "INVALIDATED"
)

// Engine executes regression runs against a local scorer.
type Engine struct {
	scorer Scorer
	now    func() time.Time
}

// New builds an Engine with the default clock.
func New(scorer Scorer) *Engine {
	return &Engine{scorer: scorer, now: time.Now}
}

func sideStat(man *manifest.Manifest, results []mock.SampleResult) (SideStat, int) {
	failures := 0
	for _, result := range results {
		if !result.OK {
			failures++
		}
	}
	lower, upper := stats.WilsonBounds(failures, len(results))
	return SideStat{
		Samples:     len(results),
		Failures:    failures,
		DefectRate:  stats.Rate(failures, len(results)),
		WilsonLower: lower,
		WilsonUpper: upper,
		Fingerprint: man.Fingerprint(),
	}, failures
}

// Run evaluates the candidate against the baseline and returns a full record.
func (e *Engine) Run(runID string, epoch int, baseline, candidate *manifest.Manifest) (*RunRecord, error) {
	if err := baseline.Validate(); err != nil {
		return nil, fmt.Errorf("baseline manifest invalid: %w", err)
	}
	if err := candidate.Validate(); err != nil {
		return nil, fmt.Errorf("candidate manifest invalid: %w", err)
	}
	if baseline.ScenarioID != candidate.ScenarioID {
		return nil, fmt.Errorf("scenario mismatch: %q vs %q", baseline.ScenarioID, candidate.ScenarioID)
	}

	sampleSetMatches := baseline.Samples.ContentHash() == candidate.Samples.ContentHash()
	baseResults := e.scorer.Score(baseline, "baseline")
	candResults := e.scorer.Score(candidate, "candidate")

	baseStat, baseFail := sideStat(baseline, baseResults)
	candStat, candFail := sideStat(candidate, candResults)

	threshold := candidate.Threshold
	delta := candStat.DefectRate - baseStat.DefectRate
	z := stats.TwoProportionZ(baseFail, baseStat.Samples, candFail, candStat.Samples)
	criticalZ := stats.SignificanceCriticalZ(0.95)
	if threshold.SignificanceZ > 0 {
		criticalZ = threshold.SignificanceZ
	}

	verdict, reason := e.gate(threshold, baseStat, candStat, delta, z, criticalZ)

	record := &RunRecord{
		ID:                   runID,
		ScenarioID:           candidate.ScenarioID,
		Epoch:                epoch,
		CreatedAt:            e.now().UTC(),
		BaselineFingerprint:  baseline.Fingerprint(),
		CandidateFingerprint: candidate.Fingerprint(),
		SampleSetHash:        candidate.Samples.ContentHash(),
		SampleCount:          candidate.SampleCount(),
		SampleSetMatches:     sampleSetMatches,
		Threshold:            threshold,
		Baseline:             baseStat,
		Candidate:            candStat,
		DeltaDefectRate:      delta,
		Z:                    z,
		CriticalZ:            criticalZ,
		Verdict:              verdict,
		Reason:               reason,
		FailedSamples:        collectFailures(baseline, baseResults, candResults),
		Fluctuation:          e.scorer.ExplainFluctuation(candidate.ScenarioID, delta),
		Attribution:          e.scorer.Attribute(baseline, candidate),
		Status:               StatusValid,
	}
	return record, nil
}

// gate implements the conservative release policy. Order matters: hard
// failures and data-sufficiency checks are evaluated before any PASS path.
func (e *Engine) gate(
	threshold manifest.Threshold,
	baseline, candidate SideStat,
	delta, z, criticalZ float64,
) (string, string) {
	samplesOK := baseline.Samples >= threshold.MinSamples &&
		candidate.Samples >= threshold.MinSamples

	if candidate.DefectRate > threshold.MaxDefectRate {
		return VerdictFail, ReasonAbsoluteRateExceeded
	}

	significantRegression := z >= criticalZ && delta > threshold.MaxDefectDelta
	if significantRegression {
		return VerdictFail, ReasonSignificantRegression
	}

	if !samplesOK {
		return VerdictInconclusive, ReasonInsufficientSamples
	}

	if delta > threshold.MaxDefectDelta {
		// Direction looks bad but the difference is not statistically
		// significant: treat it as noise, never as a pass.
		return VerdictInconclusive, ReasonStatisticalNoise
	}

	// Within the allowed delta, require the non-inferiority test to be
	// statistically significant: the upper bound of the delta confidence
	// interval must stay inside the tolerated margin. A lucky small sample
	// whose upper bound still crosses the margin cannot pass.
	upperDelta := delta + criticalZ*standardErrorOfDelta(baseline, candidate)
	if upperDelta > threshold.MaxDefectDelta {
		return VerdictInconclusive, ReasonStatisticalNoise
	}
	return VerdictPass, ReasonNonInferior
}

func standardErrorOfDelta(baseline, candidate SideStat) float64 {
	baseVariance := baseline.DefectRate * (1 - baseline.DefectRate) / float64(baseline.Samples)
	candVariance := candidate.DefectRate * (1 - candidate.DefectRate) / float64(candidate.Samples)
	return math.Sqrt(baseVariance + candVariance)
}

func collectFailures(man *manifest.Manifest, base, cand []mock.SampleResult) []FailedSample {
	baseByID := make(map[string]mock.SampleResult, len(base))
	for _, result := range base {
		baseByID[result.SampleID] = result
	}
	sampleByID := make(map[string]manifest.SampleCase, len(man.Samples.Cases))
	for _, sample := range man.Samples.Cases {
		sampleByID[sample.ID] = sample
	}
	failures := make([]FailedSample, 0)
	for _, candidateResult := range cand {
		baselineResult := baseByID[candidateResult.SampleID]
		if candidateResult.OK && baselineResult.OK {
			continue
		}
		sample := sampleByID[candidateResult.SampleID]
		failures = append(failures, FailedSample{
			SampleID:       candidateResult.SampleID,
			BaselineOK:     baselineResult.OK,
			CandidateOK:    candidateResult.OK,
			BaselineScore:  baselineResult.Score,
			CandidateScore: candidateResult.Score,
			Input:          sample.Input,
			Expected:       sample.Expected,
		})
	}
	return failures
}
