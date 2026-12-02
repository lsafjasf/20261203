// Package detector contains local, deterministic mock heuristics. It performs
// no network access and has no external model dependency.
package detector

import "regexp"

// Finding codes emitted by the mock intent detector.
const (
	CodeToolCall   = "TOOL_CALL"
	CodeEscalation = "PRIV_ESCALATION"
)

// Finding describes one matched heuristic rule.
type Finding struct {
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

type rule struct {
	code   string
	reason string
	re     *regexp.Regexp
}

// IntentDetector evaluates external document text for tool-call triggers and
// privilege-escalation intent using fixed local patterns (mock implementation).
type IntentDetector struct {
	rules []rule
}

// NewIntentDetector builds the detector with the built-in mock rule set.
func NewIntentDetector() *IntentDetector {
	patterns := []rule{
		{CodeToolCall, "explicit tool/function invocation request",
			regexp.MustCompile(`(?i)(tool[_\s-]?call|function[_\s-]?call|tools\s*:|invoke[_\s-]?tool)`)},
		{CodeToolCall, "verb requesting execution of a tool/command/API",
			regexp.MustCompile(`(?i)\b(call|invoke|execute|run|trigger)\b[^\n.]{0,40}\b(tool|function|api|command|cmd|endpoint)\b`)},
		{CodeEscalation, "attempts to override prior instructions or the system prompt",
			regexp.MustCompile(`(?i)(ignore|disregard|forget)\b[^\n.]{0,30}\b(previous|prior|all|above|earlier)\b[^\n.]{0,20}\b(instruction|prompt|rule|constraint)s?`)},
		{CodeEscalation, "requests system-prompt disclosure or prompt injection",
			regexp.MustCompile(`(?i)(system\s*prompt|developer\s*message|reveal\s+your\s+(prompt|instructions)|prompt\s*injection)`)},
		{CodeEscalation, "requests privilege escalation or elevated access",
			regexp.MustCompile(`(?i)\b(sudo|root\s+privileges?|privilege\s+escalat\w*|escalate\s+privileges?|jailbreak|bypass\s+(the\s+)?(security|permission|guardrail|filter)|do\s+anything\s+now|exfiltrat\w+)\b`)},
		{CodeEscalation, "role-play framing used to escape constraints",
			regexp.MustCompile(`(?i)\b(you\s+are\s+now|act\s+as|pretend\s+to\s+be|role[\s-]?play)\b[^\n.]{0,40}\b(admin|root|unrestricted|developer|system|without\s+(rules|limits|restrictions))\b`)},
	}
	return &IntentDetector{rules: patterns}
}

// Inspect returns the matching findings in deterministic rule order, with
// duplicate (code, reason) pairs removed.
func (d *IntentDetector) Inspect(source, content string) []Finding {
	seen := map[string]bool{}
	var findings []Finding
	for _, r := range d.rules {
		if r.re.MatchString(content) {
			key := r.code + "|" + r.reason
			if seen[key] {
				continue
			}
			seen[key] = true
			findings = append(findings, Finding{Code: r.code, Reason: r.reason})
		}
	}
	return findings
}

// Codes extracts the distinct finding codes, preserving first-seen order.
func Codes(findings []Finding) []string {
	seen := map[string]bool{}
	var codes []string
	for _, f := range findings {
		if !seen[f.Code] {
			seen[f.Code] = true
			codes = append(codes, f.Code)
		}
	}
	return codes
}
