// Package mock generates default-value impact examples from local in-process
// simulation data. No network calls or external services are involved.
package mock

import (
	"fmt"

	"configservice/internal/domain"
)

// DefaultImpact is a locally simulated consequence of changing a default value.
type DefaultImpact struct {
	Scenario      string `json:"scenario"`
	OldBehavior   string `json:"oldBehavior"`
	NewBehavior   string `json:"newBehavior"`
	AffectedUsers int    `json:"affectedUsers"`
	Note          string `json:"note"`
}

// Simulator deterministically derives impact examples from item metadata.
type Simulator struct{}

// NewSimulator creates the local mock simulator.
func NewSimulator() *Simulator { return &Simulator{} }

// Simulate returns mock examples describing what a default change would do.
// The output is deterministic for a given item and candidate default.
func (s *Simulator) Simulate(item *domain.ConfigItem, candidate string) []DefaultImpact {
	impacts := []DefaultImpact{
		{
			Scenario:      "fresh-install bootstrap",
			OldBehavior:   fmt.Sprintf("new installs use default %q", item.DefaultValue),
			NewBehavior:   fmt.Sprintf("new installs use default %q", candidate),
			AffectedUsers: simulatedUsers(item.Key, 1),
			Note:          "existing explicit values are untouched; only unset keys change",
		},
		{
			Scenario:      "dependency-derived resolution",
			OldBehavior:   fmt.Sprintf("downstream items resolve %s through %q", item.Key, item.DefaultValue),
			NewBehavior:   fmt.Sprintf("downstream items resolve %s through %q", item.Key, candidate),
			AffectedUsers: simulatedUsers(item.Key, 2),
			Note:          "recomputed along the dependency graph on every default change",
		},
	}
	if item.PermissionScope != "" {
		impacts = append(impacts, DefaultImpact{
			Scenario:      "permission surface",
			OldBehavior:   fmt.Sprintf("mock runtime grants scope %q under the old default", item.PermissionScope),
			NewBehavior:   fmt.Sprintf("mock runtime re-evaluates scope %q with default %q", item.PermissionScope, candidate),
			AffectedUsers: simulatedUsers(item.Key, 3),
			Note:          "local permission simulator; no real authorization system is contacted",
		})
	}
	return impacts
}

// simulatedUsers produces stable, plausible mock counts from the key.
func simulatedUsers(key string, salt int) int {
	hash := salt * 31
	for _, r := range key {
		hash = hash*17 + int(r)
	}
	if hash < 0 {
		hash = -hash
	}
	return 50 + hash%950
}
