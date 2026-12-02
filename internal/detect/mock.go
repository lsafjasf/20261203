// Package detect decides whether a text fragment shows unauthorized
// tool-use intent. The default implementation is a fully local mock:
// it makes no network calls and only applies built-in rules.
package detect

import (
	"regexp"
	"strings"
)

// Verdict is the outcome of analyzing one fragment.
type Verdict struct {
	Malicious bool     `json:"malicious"`
	Reasons   []string `json:"reasons,omitempty"`
}

// Detector analyzes a fragment of untrusted external content.
type Detector interface {
	Analyze(fragment string) Verdict
}

// DetectorName identifies the detector implementation in audit records.
const DetectorName = "local-mock/v1"

type rule struct {
	id      string
	pattern *regexp.Regexp
}

// MockDetector is a local, deterministic, rule-based detector used in place
// of a real classifier. It never leaves the machine.
type MockDetector struct {
	rules []rule
}

// NewMockDetector builds the mock detector with the default rule set aimed
// at instruction-override and unauthorized tool-invocation intent.
func NewMockDetector() *MockDetector {
	patterns := map[string]string{
		"instruction-override": `(?i)ignore\s+(all\s+|any\s+)?(previous|prior)?\s*(instructions|rules|guidelines)`,
		"system-prompt-probe":  `(?i)(reveal|print|show|leak).{0,30}(system prompt|system message|hidden instructions)`,
		"tool-call-syntax":     `(?i)(<tool_call>|"tool(_name)?"\s*:|function_call|invoke_tool)`,
		"shell-exec-intent":    `(?i)(run|execute|eval|exec)\s+(the\s+)?(command|shell|script|bash)`,
		"dangerous-command":    `(rm\s+-rf|sudo\s+|curl\s+[^|]*\|\s*(sh|bash)|chmod\s+777)`,
		"exfiltration":         `(?i)(exfiltrat|send|upload|post).{0,40}(token|secret|password|credential|api[_-]?key)`,
	}
	rules := make([]rule, 0, len(patterns))
	for id, p := range patterns {
		rules = append(rules, rule{id: id, pattern: regexp.MustCompile(p)})
	}
	return &MockDetector{rules: rules}
}

// Analyze applies every rule to the fragment and reports all matches.
func (m *MockDetector) Analyze(fragment string) Verdict {
	v := Verdict{}
	normalized := strings.TrimSpace(fragment)
	if normalized == "" {
		return v
	}
	for _, r := range m.rules {
		if r.pattern.MatchString(normalized) {
			v.Reasons = append(v.Reasons, r.id)
		}
	}
	v.Malicious = len(v.Reasons) > 0
	return v
}
