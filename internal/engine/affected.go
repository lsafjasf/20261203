package engine

import "configregression/internal/manifest"

// AffectedScenario pairs a baseline manifest with a candidate whose frozen
// configuration changed. Identical fingerprints are skipped because reusing
// a still-valid result is safe for an unchanged configuration.
type AffectedScenario struct {
	ScenarioID       string `json:"scenarioId"`
	Changed          bool   `json:"changed"`
	PromptChanged    bool   `json:"promptChanged"`
	ModelChanged     bool   `json:"modelChanged"`
	RetrievalChanged bool   `json:"retrievalChanged"`
	SamplesChanged   bool   `json:"samplesChanged"`
}

// Diff compares the two manifests component by component.
func Diff(baseline, candidate *manifest.Manifest) AffectedScenario {
	return AffectedScenario{
		ScenarioID:       candidate.ScenarioID,
		Changed:          baseline.Fingerprint() != candidate.Fingerprint(),
		PromptChanged:    baseline.Prompt.ContentHash() != candidate.Prompt.ContentHash(),
		ModelChanged:     baseline.Model.ContentHash() != candidate.Model.ContentHash(),
		RetrievalChanged: baseline.Retrieval.ContentHash() != candidate.Retrieval.ContentHash(),
		SamplesChanged:   baseline.Samples.ContentHash() != candidate.Samples.ContentHash(),
	}
}

// Affected returns only the manifest pairs whose fingerprints changed.
func Affected(pairs map[*manifest.Manifest]*manifest.Manifest) []AffectedScenario {
	out := make([]AffectedScenario, 0)
	for baseline, candidate := range pairs {
		diff := Diff(baseline, candidate)
		if diff.Changed {
			out = append(out, diff)
		}
	}
	return out
}
