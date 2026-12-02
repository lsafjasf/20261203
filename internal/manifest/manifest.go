// Package manifest defines the frozen configuration contract for a
// configuration regression run: prompt, model, retrieval version and the
// evaluation sample set are all pinned by content hashes.
package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// Component is a single pinned component of the serving configuration.
type Component struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Content string `json:"content"`
}

// ContentHash returns the SHA-256 digest of the component content.
func (c Component) ContentHash() string {
	sum := sha256.Sum256([]byte(c.Content))
	return hex.EncodeToString(sum[:])
}

// SampleCase is one immutable evaluation sample.
type SampleCase struct {
	ID       string            `json:"id"`
	Input    string            `json:"input"`
	Expected string            `json:"expected"`
	Labels   map[string]string `json:"labels,omitempty"`
}

// SampleSet pins the full evaluation sample set by content hash.
type SampleSet struct {
	Version string       `json:"version"`
	Cases   []SampleCase `json:"cases"`
}

// Threshold holds release gates. Threshold changes never rewrite verdicts
// that were already recorded; they only apply to new runs.
type Threshold struct {
	MinSamples      int     `json:"minSamples"`
	MaxDefectRate   float64 `json:"maxDefectRate"`
	MaxDefectDelta  float64 `json:"maxDefectDelta"`
	SignificanceZ   float64 `json:"significanceZ"`
	PassVersion     int     `json:"passVersion"`
	PreviousVersion int     `json:"previousVersion,omitempty"`
}

// Manifest is the fully frozen configuration for a scenario.
type Manifest struct {
	ScenarioID string    `json:"scenarioId"`
	Revision   int       `json:"revision"`
	Prompt     Component `json:"prompt"`
	Model      Component `json:"model"`
	Retrieval  Component `json:"retrieval"`
	Samples    SampleSet `json:"samples"`
	Threshold  Threshold `json:"threshold"`
}

// Fingerprint hashes every frozen component and the sample set, plus the
// threshold pass version. Two manifests with the same fingerprint are
// configuration-identical and can reuse still-valid results.
func (m *Manifest) Fingerprint() string {
	canonical := struct {
		ScenarioID     string `json:"scenarioId"`
		PromptHash     string `json:"promptHash"`
		ModelHash      string `json:"modelHash"`
		RetrievalHash  string `json:"retrievalHash"`
		SampleSetHash  string `json:"sampleSetHash"`
		ThresholdPassV int    `json:"thresholdPassVersion"`
	}{
		ScenarioID:     m.ScenarioID,
		PromptHash:     m.Prompt.ContentHash(),
		ModelHash:      m.Model.ContentHash(),
		RetrievalHash:  m.Retrieval.ContentHash(),
		SampleSetHash:  m.Samples.ContentHash(),
		ThresholdPassV: m.Threshold.PassVersion,
	}
	raw, _ := json.Marshal(canonical)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// ContentHash pins the whole sample set, including order and every field.
func (s *SampleSet) ContentHash() string {
	raw, _ := json.Marshal(s)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Validate rejects manifests that cannot support a trustworthy run.
func (m *Manifest) Validate() error {
	if m.ScenarioID == "" {
		return fmt.Errorf("manifest: scenarioId is required")
	}
	components := []Component{m.Prompt, m.Model, m.Retrieval}
	names := []string{"prompt", "model", "retrieval"}
	for index, component := range components {
		if component.Version == "" || component.Content == "" {
			return fmt.Errorf("manifest: component %q must pin version and content", names[index])
		}
	}
	if len(m.Samples.Cases) == 0 {
		return fmt.Errorf("manifest: evaluation sample set must not be empty")
	}
	seen := map[string]bool{}
	for _, sample := range m.Samples.Cases {
		if sample.ID == "" {
			return fmt.Errorf("manifest: every sample requires an id")
		}
		if seen[sample.ID] {
			return fmt.Errorf("manifest: duplicate sample id %q", sample.ID)
		}
		seen[sample.ID] = true
	}
	if m.Threshold.MinSamples <= 0 {
		return fmt.Errorf("manifest: threshold.minSamples must be positive")
	}
	if m.Threshold.SignificanceZ <= 0 {
		return fmt.Errorf("manifest: threshold.significanceZ must be positive")
	}
	return nil
}

// SampleCount returns the number of frozen evaluation samples.
func (m *Manifest) SampleCount() int {
	return len(m.Samples.Cases)
}
