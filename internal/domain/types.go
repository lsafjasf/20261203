package domain

import "time"

// RiskLevel describes the severity of a risk. Higher values are more severe.
type RiskLevel string

const (
	RiskNone   RiskLevel = "none"
	RiskLow    RiskLevel = "low"
	RiskMedium RiskLevel = "medium"
	RiskHigh   RiskLevel = "high"
)

// Severity ranks risk levels for aggregation.
func (r RiskLevel) Severity() int {
	switch r {
	case RiskHigh:
		return 3
	case RiskMedium:
		return 2
	case RiskLow:
		return 1
	default:
		return 0
	}
}

// MaxRisk returns the more severe of two risk levels.
func MaxRisk(a, b RiskLevel) RiskLevel {
	if a.Severity() >= b.Severity() {
		return a
	}
	return b
}

// RiskSummary aggregates the three mandatory risk dimensions for a config item.
type RiskSummary struct {
	Startup       RiskLevel `json:"startup"`
	Permission    RiskLevel `json:"permission"`
	Compatibility RiskLevel `json:"compatibility"`
}

// ConfigItem is a single configuration entry and its dependency metadata.
type ConfigItem struct {
	Key             string   `json:"key"`
	CurrentValue    string   `json:"currentValue"`
	DefaultValue    string   `json:"defaultValue"`
	ValueType       string   `json:"valueType"`
	DependsOn       []string `json:"dependsOn"`
	Description     string   `json:"description"`
	StartupImpact   bool     `json:"startupImpact"`
	PermissionScope string   `json:"permissionScope"`
	Compatibility   string   `json:"compatibility"`
	Version         int      `json:"version"`
	UpdatedAt       string   `json:"updatedAt"`
}

// ItemVersion is an immutable historical revision of a config item.
type ItemVersion struct {
	Version       int      `json:"version"`
	Value         string   `json:"value"`
	DefaultValue  string   `json:"defaultValue"`
	DependsOn     []string `json:"dependsOn"`
	ChangedAt     string   `json:"changedAt"`
	ChangeSummary string   `json:"changeSummary"`
}

// Acceptance records a human accepting the risk of a specific item revision.
type Acceptance struct {
	ID          string `json:"id"`
	ItemKey     string `json:"itemKey"`
	ItemVersion int    `json:"itemVersion"`
	AcceptedBy  string `json:"acceptedBy"`
	Reason      string `json:"reason"`
	AcceptedAt  string `json:"acceptedAt"`
	Reverted    bool   `json:"reverted"`
	RevertedAt  string `json:"revertedAt,omitempty"`
}

// RollbackRecord stores a rollback value synced to JSON storage.
type RollbackRecord struct {
	ID            string `json:"id"`
	ItemKey       string `json:"itemKey"`
	TargetVersion int    `json:"targetVersion"`
	FromVersion   int    `json:"fromVersion"`
	RollbackValue string `json:"rollbackValue"`
	Reason        string `json:"reason"`
	CreatedAt     string `json:"createdAt"`
	Applied       bool   `json:"applied"`
	AppliedAt     string `json:"appliedAt,omitempty"`
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// NowUTC is exposed so other packages share one timestamp format.
func NowUTC() string { return nowUTC() }

// NowUTCNano is used for unique, time-ordered identifiers.
func NowUTCNano() int64 { return time.Now().UTC().UnixNano() }
