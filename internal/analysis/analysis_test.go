package analysis

import (
	"strings"
	"testing"
	"time"

	"logcluster/internal/model"
)

func TestDeriveTemplateRemovesChangingValues(t *testing.T) {
	first := DeriveTemplate("request 123 for user 550e8400-e29b-41d4-a716-446655440000 timed out after 30s")
	second := DeriveTemplate("request 998 for user 123e4567-e89b-12d3-a456-426614174000 timed out after 5s")
	if first != second {
		t.Fatalf("expected the same template, got %q and %q", first, second)
	}
	if !strings.Contains(first, "<uuid>") || !strings.Contains(first, "<duration>") {
		t.Fatalf("expected placeholders in template: %q", first)
	}
}

func TestCanonicalKeyIncludesExceptionAndSource(t *testing.T) {
	base := CanonicalKey("TimeoutError", "checkout-api", "request <n> failed")
	if base == CanonicalKey("DiskError", "checkout-api", "request <n> failed") {
		t.Fatal("exception type must contribute to the canonical key")
	}
	if base == CanonicalKey("TimeoutError", "billing-api", "request <n> failed") {
		t.Fatal("source must contribute to the canonical key")
	}
}

func TestClassifyAndRepresentativeAreLocalAndDeterministic(t *testing.T) {
	event := model.Event{
		ID:            "evt_1",
		Level:         "error",
		ExceptionType: "RequestError",
		Source:        "checkout-api",
		Template:      "upstream request timed out after <duration>",
		Message:       "upstream request timed out after 30s",
		StackTrace:    "at payment.Client.Do",
		Timestamp:     time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC),
	}
	classification := Classify(event)
	if classification.Category != "timeout" {
		t.Fatalf("expected timeout classification, got %#v", classification)
	}
	if classification.Generator != "local-mock-v1" {
		t.Fatalf("expected local mock generator, got %q", classification.Generator)
	}

	representative := Representative([]model.Event{event})
	if representative.EventID != event.ID || representative.Message != event.Message {
		t.Fatalf("unexpected representative: %#v", representative)
	}
}
