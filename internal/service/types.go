package service

import "specdiff/internal/model"

type CompareRequest struct {
	ProductID     string `json:"productId"`
	BaselineID    string `json:"baselineId"`
	SpecVersionID string `json:"specVersionId"`
	Refresh       bool   `json:"refresh"`
	SnapshotID    string `json:"snapshotId,omitempty"`
}

type ConclusionRequest struct {
	ProductID     string `json:"productId"`
	BaselineID    string `json:"baselineId"`
	SpecVersionID string `json:"specVersionId"`
	FieldKey      string `json:"fieldKey"`
	Verdict       string `json:"verdict"`
	Note          string `json:"note"`
}

type ConflictRequest struct {
	ProductID     string `json:"productId"`
	BaselineID    string `json:"baselineId"`
	SpecVersionID string `json:"specVersionId"`
	FieldKey      string `json:"fieldKey"`
	Description   string `json:"description"`
}

type BaselineUpdateRequest struct {
	SpecVersionID string            `json:"specVersionId"`
	Values        map[string]string `json:"values"`
}

type RegenerateBaselineRequest struct {
	SpecVersionID string `json:"specVersionId"`
}

type RegenerateBaselineResult struct {
	Baseline  model.Baseline `json:"baseline"`
	Preserved bool           `json:"preserved"`
	Message   string         `json:"message"`
}

type SpecActionResult struct {
	Event      model.SpecEvent   `json:"event"`
	Runtime    model.Runtime     `json:"runtime"`
	ActiveSpec model.SpecVersion `json:"activeSpec"`
}
