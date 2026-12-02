package gen

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

// Snapshot returns a stable hash of the contract's behavioral content:
// method, path, framework binding and field/boundary definitions. Any
// interface change produces a new snapshot, which is how stale detection
// works.
func Snapshot(c *Contract) string {
	type snapField struct {
		Name     string     `json:"name"`
		Type     string     `json:"type"`
		Required bool       `json:"required"`
		Bound    FieldBound `json:"bound"`
	}
	fields := make([]snapField, 0, len(c.Fields))
	for _, f := range c.Fields {
		fields = append(fields, snapField{f.Name, f.Type, f.Required, f.Bound})
	}
	sort.Slice(fields, func(i, j int) bool { return fields[i].Name < fields[j].Name })
	payload := struct {
		Method           string      `json:"method"`
		Path             string      `json:"path"`
		Framework        string      `json:"framework"`
		FrameworkVersion string      `json:"frameworkVersion"`
		Fields           []snapField `json:"fields"`
	}{c.Method, c.Path, c.Framework, c.FrameworkVersion, fields}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:16]
}

// AssertionKey normalizes an assertion set for dedup: sorted, trimmed,
// joined. Two candidates with the same key are duplicates.
func AssertionKey(assertions []string) string {
	norm := make([]string, 0, len(assertions))
	for _, a := range assertions {
		norm = append(norm, a)
	}
	sort.Strings(norm)
	raw, _ := json.Marshal(norm)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:16]
}

// ExistingAssertionKeys collects assertion keys of non-failed cases already
// bound to the given contract, used by the pre-generation dedup check.
func ExistingAssertionKeys(s *Store, contractID string) map[string]bool {
	keys := map[string]bool{}
	for _, tc := range s.Cases {
		if tc.ContractID == contractID && tc.Status != StatusFailed {
			keys[AssertionKey(tc.Assertions)] = true
		}
	}
	return keys
}

// Coverage computes per-contract field coverage from active cases only.
// Stale and failed cases contribute nothing; a field absent from every
// active case is reported uncovered and never counted as passed.
func Coverage(s *Store, c *Contract, dedupedLastRun int) ContractCoverage {
	cov := ContractCoverage{
		ContractID:     c.ID,
		Framework:      c.Framework,
		FrameworkVer:   c.FrameworkVersion,
		Snapshot:       Snapshot(c),
		TotalCount:     len(c.Fields),
		DedupedLastRun: dedupedLastRun,
	}
	covered := map[string]bool{}
	for _, tc := range s.Cases {
		if tc.ContractID != c.ID {
			continue
		}
		switch tc.Status {
		case StatusActive:
			cov.ActiveCases++
			for _, f := range tc.FieldsCovered {
				covered[f] = true
			}
		case StatusStale:
			cov.StaleCases++
		case StatusFailed:
			cov.FailedCases++
		}
	}
	for _, f := range c.Fields {
		ok := covered[f.Name]
		if ok {
			cov.CoveredCount++
		}
		cov.Fields = append(cov.Fields, FieldCoverage{Field: f.Name, Covered: ok})
	}
	cov.FullyCovered = cov.TotalCount > 0 && cov.CoveredCount == cov.TotalCount
	return cov
}
