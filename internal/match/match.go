// Package match computes duplicate candidates from report symptoms, versions
// and paths using only the Go standard library. It suggests candidates; it
// never mutates clusters, so incremental scans cannot overwrite manual merges.
package match

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"feedbackmerge/internal/mockai"
	"feedbackmerge/internal/store"
)

const (
	WeightSymptom = 0.5
	WeightVersion = 0.2
	WeightPath    = 0.3
	Threshold     = 0.35
)

var tokenRe = regexp.MustCompile(`[\p{L}\p{N}]+`)

// tokenize keeps latin words/numbers and emits CJK bigrams so Chinese
// symptoms still get meaningful overlap without any external NLP library.
func tokenize(s string) map[string]bool {
	out := map[string]bool{}
	for _, raw := range tokenRe.FindAllString(strings.ToLower(s), -1) {
		if isCJK(raw) {
			runes := []rune(raw)
			if len(runes) == 1 {
				out[raw] = true
				continue
			}
			for i := 0; i < len(runes)-1; i++ {
				out[string(runes[i:i+2])] = true
			}
		} else {
			out[raw] = true
		}
	}
	return out
}

func isCJK(s string) bool {
	for _, r := range s {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	return false
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for t := range a {
		if b[t] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func normalizeVersion(v string) []string {
	v = strings.TrimSpace(strings.ToLower(v))
	v = strings.TrimPrefix(v, "v")
	return strings.FieldsFunc(v, func(r rune) bool {
		return r == '.' || r == '-' || r == '_'
	})
}

// versionScore is 1.0 for identical versions, 0.6 when the major.minor prefix
// matches (patch-level differences), and 0 otherwise.
func versionScore(a, b string) float64 {
	pa, pb := normalizeVersion(a), normalizeVersion(b)
	if len(pa) == 0 || len(pb) == 0 {
		return 0
	}
	if strings.Join(pa, ".") == strings.Join(pb, ".") {
		return 1
	}
	n := len(pa)
	if len(pb) < n {
		n = len(pb)
	}
	if n >= 2 && pa[0] == pb[0] && pa[1] == pb[1] {
		return 0.6
	}
	return 0
}

// pathScore rewards common path segments, weighted toward longer suffixes.
func pathScore(a, b string) float64 {
	pa := splitPath(a)
	pb := splitPath(b)
	if len(pa) == 0 || len(pb) == 0 {
		return 0
	}
	inter := 0
	seen := map[string]bool{}
	for _, x := range pa {
		seen[x] = true
	}
	for _, x := range pb {
		if seen[x] {
			inter++
		}
	}
	base := float64(inter) / float64(max(len(pa), len(pb)))
	if last(pa) == last(pb) && last(pa) != "" {
		base = max(base, 0.8)
	}
	return base
}

func splitPath(p string) []string {
	p = strings.TrimSpace(strings.ToLower(p))
	var parts []string
	for _, x := range strings.FieldsFunc(p, func(r rune) bool {
		return r == '/' || r == '\\'
	}) {
		if x != "" {
			parts = append(parts, x)
		}
	}
	return parts
}

func last(xs []string) string {
	if len(xs) == 0 {
		return ""
	}
	return xs[len(xs)-1]
}

// Scan compares every report pair and returns candidates above Threshold.
// Withdrawn reports are skipped because their evidence was retracted.
func Scan(reports []store.Report) []store.Candidate {
	type pair struct {
		a, b          store.Report
		sym, ver, pat float64
	}
	var pairs []pair
	for i := 0; i < len(reports); i++ {
		for j := i + 1; j < len(reports); j++ {
			a, b := reports[i], reports[j]
			if a.Withdrawn || b.Withdrawn {
				continue
			}
			sym := jaccard(tokenize(a.Symptom), tokenize(b.Symptom))
			ver := versionScore(a.Version, b.Version)
			pat := pathScore(a.Path, b.Path)
			score := sym*WeightSymptom + ver*WeightVersion + pat*WeightPath
			if score >= Threshold {
				pairs = append(pairs, pair{a: a, b: b, sym: sym, ver: ver, pat: pat})
			}
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		return pairs[i].sym*WeightSymptom+pairs[i].ver*WeightVersion+pairs[i].pat*WeightPath >
			pairs[j].sym*WeightSymptom+pairs[j].ver*WeightVersion+pairs[j].pat*WeightPath
	})
	out := make([]store.Candidate, 0, len(pairs))
	now := time.Now().UTC()
	for _, p := range pairs {
		score := p.sym*WeightSymptom + p.ver*WeightVersion + p.pat*WeightPath
		c := store.Candidate{
			ReportA:     p.a.ID,
			ReportB:     p.b.ID,
			Score:       round(score),
			Symptom:     round(p.sym),
			Version:     round(p.ver),
			Path:        round(p.pat),
			Reasons:     mockai.SimilarReasons(p.a, p.b, p.sym, p.ver, p.pat),
			Gaps:        mockai.EvidenceGaps(p.a, p.b),
			Status:      "open",
			GeneratedAt: now,
		}
		out = append(out, c)
	}
	return out
}

func round(f float64) float64 {
	return float64(int(f*1000+0.5)) / 1000
}
