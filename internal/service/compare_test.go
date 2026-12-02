package service

import (
	"errors"
	"testing"

	"specdiff/internal/apperr"
)

func TestCompareBindsSpecificationAndBaseline(t *testing.T) {
	svc, _ := newTestService(t)
	result, err := svc.Compare(CompareRequest{
		ProductID:     "prod-atlas",
		BaselineID:    "baseline-nova-manual",
		SpecVersionID: "spec-2026.11",
	})
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if result.Status != "comparable" || result.Binding.Mixed {
		t.Fatalf("expected comparable binding, got %+v", result.Binding)
	}
	if result.Binding.SpecVersionID != "spec-2026.11" || result.Binding.BaselineID != "baseline-nova-manual" {
		t.Fatalf("comparison is not bound to version and baseline: %+v", result.Binding)
	}
	if result.Snapshot == nil || result.ID != result.Snapshot.ID {
		t.Fatalf("expected persisted snapshot, got %+v", result.Snapshot)
	}
	battery := findFieldResult(t, result, "battery_capacity")
	if battery.Status != "different" || battery.Candidate == nil {
		t.Fatalf("expected mock candidate on battery diff, got %+v", battery)
	}
	ingress := findFieldResult(t, result, "ingress_protection")
	if ingress.Status != "equal" {
		t.Fatalf("compact normalization should make IP68 equal: %+v", ingress)
	}

	again, err := svc.Compare(CompareRequest{
		ProductID:     "prod-atlas",
		BaselineID:    "baseline-nova-manual",
		SpecVersionID: "spec-2026.11",
	})
	if err != nil {
		t.Fatalf("compare again: %v", err)
	}
	if again.ID != result.ID {
		t.Fatalf("expected stable snapshot, got %s then %s", result.ID, again.ID)
	}
}

func TestMixedVersionsAreIncomparable(t *testing.T) {
	svc, _ := newTestService(t)
	result, err := svc.Compare(CompareRequest{
		ProductID:     "prod-atlas",
		BaselineID:    "baseline-nova-legacy",
		SpecVersionID: "spec-2026.11",
	})
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if result.Status != "incomparable" || result.Reason != "mixed_versions" {
		t.Fatalf("expected incomparable result, got %s / %s", result.Status, result.Reason)
	}
	if !result.Binding.Mixed || len(result.Binding.Mismatches) == 0 || result.Snapshot != nil {
		t.Fatalf("expected mixed binding without snapshot: %+v", result.Binding)
	}
	_, err = svc.CreateConclusion(ConclusionRequest{
		ProductID:     "prod-atlas",
		BaselineID:    "baseline-nova-legacy",
		SpecVersionID: "spec-2026.11",
		FieldKey:      "warranty",
		Verdict:       "confirmed_diff",
		Note:          "cross-version conclusion should be rejected",
	})
	var typed *apperr.Error
	if !errors.As(err, &typed) || typed.Code != "mixed_versions" {
		t.Fatalf("expected mixed_versions error, got %v", err)
	}
}
