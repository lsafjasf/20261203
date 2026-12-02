package normalize

import (
	"testing"

	"specdiff/internal/model"
)

func TestFieldNormalization(t *testing.T) {
	tests := []struct {
		name     string
		def      model.FieldDef
		raw      string
		expected string
	}{
		{
			name:     "compact decimal and unit",
			def:      model.FieldDef{Type: "number"},
			raw:      " 6.730 英寸 ",
			expected: "6.73",
		},
		{
			name:     "thousands separator integer",
			def:      model.FieldDef{Type: "integer"},
			raw:      "5,400 mAh",
			expected: "5400",
		},
		{
			name:     "text compact",
			def:      model.FieldDef{Type: "text", Normalize: "compact"},
			raw:      " ip 68 ",
			expected: "ip68",
		},
		{
			name:     "chinese boolean",
			def:      model.FieldDef{Type: "boolean"},
			raw:      "是",
			expected: "true",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := Field(test.def, test.raw)
			if got.Value != test.expected {
				t.Fatalf("expected %q, got %q", test.expected, got.Value)
			}
		})
	}
}

func TestNumberFallbackKeepsComparableText(t *testing.T) {
	got := Field(model.FieldDef{Type: "number"}, "待公布")
	if got.Value != "待公布" || len(got.Warnings) == 0 {
		t.Fatalf("expected text fallback with warning, got %+v", got)
	}
}
