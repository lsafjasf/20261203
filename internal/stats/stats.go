// Package stats contains the pure statistical primitives used by the
// regression gate. All functions are deterministic and side-effect free.
package stats

import "math"

// Rate returns the observed defect rate for count failures out of n samples.
func Rate(failures, n int) float64 {
	if n <= 0 {
		return 0
	}
	return float64(failures) / float64(n)
}

// WilsonBounds returns the 95% Wilson score interval for a proportion.
func WilsonBounds(failures, n int) (lower, upper float64) {
	if n <= 0 {
		return 0, 0
	}
	const z = 1.959963984540054 // standard normal 0.975 quantile
	phat := Rate(failures, n)
	z2 := z * z
	denominator := 1 + z2/float64(n)
	center := (phat + z2/(2*float64(n))) / denominator
	half := (z * math.Sqrt((phat*(1-phat)+z2/(4*float64(n)))/float64(n))) / denominator
	return center - half, center + half
}

// TwoProportionZ runs an unpooled two-proportion test comparing the
// candidate defect rate against the baseline. A positive value means the
// candidate defect rate is higher (a regression direction).
func TwoProportionZ(baseFail, baseN, candFail, candN int) float64 {
	if baseN <= 0 || candN <= 0 {
		return 0
	}
	p1 := Rate(baseFail, baseN)
	p2 := Rate(candFail, candN)
	standardError := math.Sqrt(p1*(1-p1)/float64(baseN) + p2*(1-p2)/float64(candN))
	if standardError == 0 {
		return 0
	}
	return (p2 - p1) / standardError
}

// NormalCDF is the standard normal cumulative distribution function.
func NormalCDF(x float64) float64 {
	return 0.5 * (1 + math.Erf(x/math.Sqrt2))
}

// inverseNormal implements Peter Acklam's rational approximation of the
// inverse standard normal CDF. Absolute error is below ~1.15e-9, which is
// more than enough for two-sided significance gates.
func inverseNormal(p float64) float64 {
	const (
		a1 = -3.969683028665376e+01
		a2 = 2.209460984245205e+02
		a3 = -2.759285104469687e+02
		a4 = 1.383577518672690e+02
		a5 = -3.066479806614716e+01
		a6 = 2.506628277459239e+00

		b1 = -5.447609879822406e+01
		b2 = 1.615858368580409e+02
		b3 = -1.556989798598866e+02
		b4 = 6.680131188771972e+01
		b5 = -1.328068155288572e+01

		c1 = -7.784894002430293e-03
		c2 = -3.223964580411365e-01
		c3 = -2.400758277161838e+00
		c4 = -2.549732539343734e+00
		c5 = 4.374664141464968e+00
		c6 = 2.938163982698783e+00

		d1 = 7.784695709041462e-03
		d2 = 3.224671290700398e-01
		d3 = 2.445134137142996e+00
		d4 = 3.754408661907416e+00

		plow  = 0.02425
		phigh = 1 - plow
	)
	switch {
	case p <= 0:
		return math.Inf(-1)
	case p >= 1:
		return math.Inf(1)
	case p < plow:
		q := math.Sqrt(-2 * math.Log(p))
		return (((((c1*q+c2)*q+c3)*q+c4)*q+c5)*q + c6) /
			((((d1*q+d2)*q+d3)*q+d4)*q + 1)
	case p > phigh:
		q := math.Sqrt(-2 * math.Log(1-p))
		return -(((((c1*q+c2)*q+c3)*q+c4)*q+c5)*q + c6) /
			((((d1*q+d2)*q+d3)*q+d4)*q + 1)
	default:
		q := p - 0.5
		r := q * q
		return (((((a1*r+a2)*r+a3)*r+a4)*r+a5)*r + a6) * q /
			(((((b1*r+b2)*r+b3)*r+b4)*r+b5)*r + 1)
	}
}

// SignificanceCriticalZ returns the critical z for a two-sided test at the
// given confidence level (for example 0.95 yields ~1.96).
func SignificanceCriticalZ(confidence float64) float64 {
	if confidence <= 0 || confidence >= 1 {
		return 0
	}
	return inverseNormal(1 - (1-confidence)/2)
}
