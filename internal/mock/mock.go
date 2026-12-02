// Package mock provides the fully local stand-in for the model/retrieval
// stack. Scoring is deterministic: the same frozen manifest always yields
// the same per-sample results, so reruns are reproducible. Fluctuation
// explanations and candidate attribution are produced here as well.
package mock

import (
	"crypto/sha256"
	"fmt"
	"math/rand/v2"

	"configregression/internal/manifest"
)

// Profile describes the local, hand-authored behavior of a scenario.
type Profile struct {
	ScenarioID          string  `json:"scenarioId"`
	BaseDefectRate      float64 `json:"baseDefectRate"`
	CandidateDefectRate float64 `json:"candidateDefectRate"`
	NoiseSE             float64 `json:"noiseStandardError"`
	// LockDefectCount, when positive, forces exactly this many deterministic
	// defects on both sides so a noise-level scenario is reproducible.
	LockDefectCount    int      `json:"lockDefectCount,omitempty"`
	FluctuationDrivers []string `json:"fluctuationDrivers"`
	RootCauseHints     []string `json:"rootCauseHints"`
}

// SampleResult is the mock verdict for one evaluation sample.
type SampleResult struct {
	SampleID string  `json:"sampleId"`
	OK       bool    `json:"ok"`
	Score    float64 `json:"score"`
	Reason   string  `json:"reason"`
}

// FluctuationExplanation explains an observed delta in local terms.
type FluctuationExplanation struct {
	ScenarioID    string   `json:"scenarioId"`
	ObservedDelta float64  `json:"observedDelta"`
	NoiseBound    float64  `json:"noiseBound"`
	WithinNoise   bool     `json:"withinNoise"`
	Explanation   string   `json:"explanation"`
	Drivers       []string `json:"drivers"`
	Source        string   `json:"source"`
}

// ComponentAttribution is the mock's local guess at why quality moved.
type ComponentAttribution struct {
	Component  string  `json:"component"`
	Changed    bool    `json:"changed"`
	Likelihood float64 `json:"likelihood"`
	Rationale  string  `json:"rationale"`
}

// LocalMock is the deterministic local scorer and attribution provider.
type LocalMock struct {
	profiles map[string]Profile
}

// NewLocalMock builds a mock from local profiles. Missing profiles fall back
// to a conservative default so the service never depends on the network.
func NewLocalMock(profiles []Profile) *LocalMock {
	indexed := make(map[string]Profile, len(profiles))
	for _, profile := range profiles {
		indexed[profile.ScenarioID] = profile
	}
	return &LocalMock{profiles: indexed}
}

func (m *LocalMock) profile(scenarioID string) Profile {
	if profile, ok := m.profiles[scenarioID]; ok {
		return profile
	}
	return Profile{
		ScenarioID:          scenarioID,
		BaseDefectRate:      0.10,
		CandidateDefectRate: 0.10,
		NoiseSE:             0.03,
		FluctuationDrivers:  []string{"未配置本地 mock profile，使用保守默认参数"},
		RootCauseHints:      []string{"缺少本地 profile，无法定位候选变更"},
	}
}

func deterministicRNG(scenarioID, side, sampleID string) *rand.ChaCha8 {
	sum := sha256.Sum256([]byte(scenarioID + "|" + side + "|" + sampleID))
	return rand.NewChaCha8(sum)
}

// Score evaluates every frozen sample for the given side ("baseline" or
// "candidate"). The result is a pure function of the manifest and profile.
func (m *LocalMock) Score(man *manifest.Manifest, side string) []SampleResult {
	profile := m.profile(man.ScenarioID)
	defectRate := profile.BaseDefectRate
	if side == "candidate" {
		defectRate = profile.CandidateDefectRate
	}
	results := make([]SampleResult, 0, len(man.Samples.Cases))
	for index, sample := range man.Samples.Cases {
		if profile.LockDefectCount > 0 {
			defective := index < profile.LockDefectCount
			result := SampleResult{SampleID: sample.ID, OK: !defective}
			if defective {
				result.Score = 0.2
				result.Reason = "本地 mock 锁定缺陷(受控噪声场景)"
			} else {
				result.Score = 0.9
				result.Reason = "本地 mock 判定通过(受控)"
			}
			results = append(results, result)
			continue
		}
		rng := rand.New(deterministicRNG(man.ScenarioID, side, sample.ID))
		draw := rng.Float64()
		defective := draw < defectRate
		result := SampleResult{SampleID: sample.ID, OK: !defective}
		if defective {
			result.Score = rng.Float64() * 0.4
			result.Reason = fmt.Sprintf("本地 mock 判定缺陷(side=%s, rate=%.3f)", side, defectRate)
		} else {
			result.Score = 0.6 + rng.Float64()*0.4
			result.Reason = "本地 mock 判定通过"
		}
		results = append(results, result)
	}
	return results
}

// ExplainFluctuation produces a local explanation of the observed delta.
func (m *LocalMock) ExplainFluctuation(scenarioID string, observedDelta float64) FluctuationExplanation {
	profile := m.profile(scenarioID)
	absolute := observedDelta
	if absolute < 0 {
		absolute = -absolute
	}
	within := absolute <= profile.NoiseSE
	verdict := "超出本地噪声带，属于真实质量移动"
	if within {
		verdict = "落在本地噪声带内，属于统计波动，不能据此放行"
	}
	return FluctuationExplanation{
		ScenarioID:    scenarioID,
		ObservedDelta: observedDelta,
		NoiseBound:    profile.NoiseSE,
		WithinNoise:   within,
		Explanation:   verdict,
		Drivers:       profile.FluctuationDrivers,
		Source:        "local-mock",
	}
}

// Attribute maps an observed candidate change onto the pinned components.
func (m *LocalMock) Attribute(base, candidate *manifest.Manifest) []ComponentAttribution {
	profile := m.profile(candidate.ScenarioID)
	components := []struct {
		name       string
		base, cand manifest.Component
	}{
		{"prompt", base.Prompt, candidate.Prompt},
		{"model", base.Model, candidate.Model},
		{"retrieval", base.Retrieval, candidate.Retrieval},
	}
	out := make([]ComponentAttribution, 0, len(components))
	for index, component := range components {
		changed := component.base.ContentHash() != component.cand.ContentHash()
		likelihood := 0.0
		rationale := "组件未变更，排除为候选归因"
		if changed {
			likelihood = 0.34
			if index < len(profile.RootCauseHints) {
				rationale = profile.RootCauseHints[index]
			} else {
				rationale = fmt.Sprintf("本地 mock 怀疑 %s 版本变更引入质量移动", component.name)
			}
		}
		out = append(out, ComponentAttribution{
			Component: component.name, Changed: changed,
			Likelihood: likelihood, Rationale: rationale,
		})
	}
	return out
}
