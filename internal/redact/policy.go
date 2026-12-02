package redact

import (
	"strings"
)

// Strategy names supported by the engine.
const (
	StrategyMask     = "mask"     // replace the whole value with ***
	StrategyPartial  = "partial"  // keep a prefix/suffix, mask the middle
	StrategyHash     = "hash"     // replace with a truncated sha256 digest
	StrategyTokenize = "tokenize" // replace with a recoverable token
	StrategyDrop     = "drop"     // remove the field entirely
)

// Policy describes how one class of fields is redacted. Caller, Model and
// Purpose are matched with "*" wildcards; the most specific policy wins.
type Policy struct {
	ID       string         `json:"id"`
	Field    string         `json:"field"` // dot path, "*" matches one segment, "**" the rest
	Callers  []string       `json:"callers"`
	Models   []string       `json:"models"`
	Purposes []string       `json:"purposes"`
	Strategy string         `json:"strategy"`
	Params   map[string]any `json:"params,omitempty"`
	Required bool           `json:"required"` // failure terminates the tool result
}

// Scope identifies who asked for the tool result and why.
type Scope struct {
	Caller  string
	Model   string
	Purpose string
}

func wildcardMatch(pattern, value string) bool {
	if pattern == "*" {
		return true
	}
	if strings.HasSuffix(pattern, "*") {
		return strings.HasPrefix(value, strings.TrimSuffix(pattern, "*"))
	}
	return pattern == value
}

func anyMatch(patterns []string, value string) bool {
	if len(patterns) == 0 {
		return true
	}
	for _, p := range patterns {
		if wildcardMatch(p, value) {
			return true
		}
	}
	return false
}

// fieldMatch reports whether the policy field pattern matches a concrete
// dot-separated path. "*" matches exactly one segment, "**" matches the
// remaining segments.
func fieldMatch(pattern, path string) bool {
	pp := strings.Split(pattern, ".")
	sp := strings.Split(path, ".")
	return matchSegs(pp, sp)
}

func matchSegs(pattern, path []string) bool {
	if len(pattern) == 0 {
		return len(path) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(path); i++ {
			if matchSegs(pattern[1:], path[i:]) {
				return true
			}
		}
		return false
	}
	if len(path) == 0 {
		return false
	}
	if pattern[0] != "*" && pattern[0] != path[0] {
		return false
	}
	return matchSegs(pattern[1:], path[1:])
}

// specificity ranks a policy so the most specific match wins.
func specificity(p Policy) int {
	score := 0
	for _, seg := range strings.Split(p.Field, ".") {
		switch seg {
		case "**":
			score += 0
		case "*":
			score += 1
		default:
			score += 2
		}
	}
	for _, list := range [][]string{p.Callers, p.Models, p.Purposes} {
		for _, v := range list {
			if v != "*" {
				score += 4
			}
		}
	}
	return score
}

// Match returns the most specific policy covering (path, scope), if any.
func Match(policies []Policy, path string, scope Scope) (Policy, bool) {
	best := -1
	var out Policy
	for _, p := range policies {
		if !fieldMatch(p.Field, path) {
			continue
		}
		if !anyMatch(p.Callers, scope.Caller) ||
			!anyMatch(p.Models, scope.Model) ||
			!anyMatch(p.Purposes, scope.Purpose) {
			continue
		}
		if s := specificity(p); s > best {
			best = s
			out = p
		}
	}
	return out, best >= 0
}
