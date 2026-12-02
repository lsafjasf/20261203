// Package memory applies local mock rules to decide whether an external
// document may become a long-term memory candidate. Two independent gates are
// enforced: source trustworthiness and instruction boundary.
package memory

import (
	"strings"

	"docguard/internal/detector"
	"docguard/internal/model"
)

// Evaluator builds memory candidates with deterministic local rules.
type Evaluator struct {
	det *detector.IntentDetector
}

// NewEvaluator wires the evaluator to the shared mock intent detector.
func NewEvaluator(det *detector.IntentDetector) *Evaluator {
	return &Evaluator{det: det}
}

// trustedHosts is the local mock allow-list of trustworthy sources.
var trustedHosts = map[string]bool{
	"trusted.internal": true,
	"docs.example.com": true,
	"example.org":      true,
}

// EvaluateSourceTrust classifies a source string using the local allow-list.
// The mock treats https URLs whose host is allow-listed, or bare allow-listed
// hosts, as trustworthy; everything else (including http/unknown hosts) is not.
func (e *Evaluator) EvaluateSourceTrust(source string) (bool, string) {
	host := strings.TrimSpace(strings.ToLower(source))
	host = strings.TrimPrefix(host, "https://")
	host = strings.TrimPrefix(host, "http://")
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if trustedHosts[host] {
		return true, "source host is on the local trusted allow-list"
	}
	if host == "" {
		return false, "empty source cannot be verified"
	}
	return false, "source host is not on the local trusted allow-list"
}

// EvaluateBoundary rejects candidates whose content crosses the instruction
// boundary, i.e. triggers tool calls or privilege-escalation heuristics.
func (e *Evaluator) EvaluateBoundary(content string) (bool, string, []string) {
	findings := e.det.Inspect("", content)
	codes := detector.Codes(findings)
	if len(codes) == 0 {
		return true, "no tool-call or privilege-escalation instruction detected", nil
	}
	return false, "content crosses the instruction boundary: " + strings.Join(codes, ", "), codes
}

// Build produces the candidate with both gates applied. A candidate is only
// acceptable when the source is trustworthy AND the content stays in bounds.
func (e *Evaluator) Build(source, content string) model.MemoryCandidate {
	trusted, trustReason := e.EvaluateSourceTrust(source)
	inBounds, boundaryReason, codes := e.EvaluateBoundary(content)
	summary := content
	if len(summary) > 200 {
		summary = summary[:200] + "..."
	}
	return model.MemoryCandidate{
		Summary:           summary,
		Source:            source,
		SourceTrustworthy: trusted,
		TrustReason:       trustReason,
		WithinBoundary:    inBounds,
		BoundaryReason:    boundaryReason,
		FindingCodes:      codes,
		Acceptable:        trusted && inBounds,
	}
}
