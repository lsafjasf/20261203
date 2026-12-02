package stats

import (
	"math"
	"testing"
)

func approx(t *testing.T, got, want, tolerance float64, label string) {
	t.Helper()
	if math.Abs(got-want) > tolerance {
		t.Fatalf("%s = %.6f, want %.6f (±%.6f)", label, got, want, tolerance)
	}
}

func TestRateAndWilson(t *testing.T) {
	approx(t, Rate(3, 10), 0.3, 1e-9, "rate")
	lower, upper := WilsonBounds(3, 10)
	if !(lower < 0.3 && upper > 0.3) {
		t.Fatalf("wilson interval [%.3f, %.3f] must contain 0.3", lower, upper)
	}
	if lower < 0 || upper > 1 {
		t.Fatalf("wilson bounds outside [0,1]: %.3f %.3f", lower, upper)
	}
}

func TestTwoProportionZDirection(t *testing.T) {
	// Higher candidate defect rate must produce a positive z (regression).
	if got := TwoProportionZ(8, 100, 25, 100); got <= 2 {
		t.Fatalf("expected strongly positive z for regression, got %.3f", got)
	}
	// Equal proportions must give z == 0.
	if got := TwoProportionZ(10, 100, 10, 100); got != 0 {
		t.Fatalf("expected z=0 for equal rates, got %.3f", got)
	}
	// Improvement must be negative z.
	if got := TwoProportionZ(25, 100, 8, 100); got >= -2 {
		t.Fatalf("expected strongly negative z for improvement, got %.3f", got)
	}
}

func TestSignificanceCriticalZ(t *testing.T) {
	approx(t, SignificanceCriticalZ(0.95), 1.959964, 1e-4, "critical z 95%")
	approx(t, NormalCDF(SignificanceCriticalZ(0.95)), 0.975, 1e-4, "cdf of critical z")
}
