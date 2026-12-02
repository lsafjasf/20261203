// Package moderation is the local, deterministic content-safety mock. It
// provides the category catalog and turns text plus a rule-version snapshot
// into categorized hit fragments (the editable fragments of an appeal).
// No network access and no third-party dependencies.
package moderation

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"appealguard/internal/domain"
)

// Mock is the local detector. It is stateless and safe for concurrent use.
type Mock struct {
	Categories []domain.Category
}

// New returns the built-in local mock with its category catalog.
func New() *Mock {
	return &Mock{Categories: Categories()}
}

// Categories is the mock-provided classification catalog.
func Categories() []domain.Category {
	return []domain.Category{
		{Code: "violence", Name: "暴力恐怖", Severity: "high", Color: "#d92d20", Hint: "武器、爆炸物、恐怖主义等"},
		{Code: "porn", Name: "色情低俗", Severity: "high", Color: "#b54708", Hint: "色情、裸露、招嫖等"},
		{Code: "gambling", Name: "赌博违法", Severity: "high", Color: "#b42318", Hint: "赌博平台、玩法、引流等"},
		{Code: "fraud", Name: "诈骗与虚假交易", Severity: "high", Color: "#dc6803", Hint: "诈骗话术、刷量、虚假交易等"},
		{Code: "misinfo", Name: "虚假信息", Severity: "medium", Color: "#175cd3", Hint: "冒充官方、紧急通知、谣言等"},
		{Code: "abuse", Name: "辱骂骚扰", Severity: "medium", Color: "#9337d9", Hint: "人身攻击、辱骂、骚扰等"},
		{Code: "ads", Name: "广告引流", Severity: "medium", Color: "#067647", Hint: "站外联系方式、违规营销等"},
	}
}

// CategoryMap indexes categories by code.
func (m *Mock) CategoryMap() map[string]domain.Category {
	out := make(map[string]domain.Category, len(m.Categories))
	for _, c := range m.Categories {
		out[c.Code] = c
	}
	return out
}

// Version finds a rule-version snapshot by version string.
func Version(rf *domain.RulesFile, version string) (*domain.RuleVersion, error) {
	for i := range rf.Versions {
		if rf.Versions[i].Version == version {
			return &rf.Versions[i], nil
		}
	}
	return nil, fmt.Errorf("%w: rule version %q", domain.ErrNotFound, version)
}

// EffectiveRules returns the rules of activeVersion with rules revoked by
// upheld appeals filtered out. Rule rollback only changes activeVersion;
// revocations are an independent, persisted dimension.
func EffectiveRules(rf *domain.RulesFile, activeVersion string, revoked map[string]domain.Revocation) []domain.Rule {
	rv, err := Version(rf, activeVersion)
	if err != nil {
		return nil
	}
	out := make([]domain.Rule, 0, len(rv.Rules))
	for _, rule := range rv.Rules {
		if _, ok := revoked[rule.ID]; ok {
			continue
		}
		out = append(out, rule)
	}
	return out
}

type candidate struct {
	start, end int
	rule       domain.Rule
	keyword    string
}

// Scan evaluates text against the given rules and returns non-overlapping hit
// fragments with rune offsets. Candidates are resolved longest-first so a
// phrase such as "在线赌场" wins over the nested keyword "赌场".
func (m *Mock) Scan(text string, ruleVersion string, rules []domain.Rule) []domain.HitFragment {
	runes := []rune(text)
	lowerText := []rune(strings.ToLower(text))

	var candidates []candidate
	for _, rule := range rules {
		for _, kw := range rule.Keywords {
			kwRunes := []rune(strings.ToLower(strings.TrimSpace(kw)))
			if len(kwRunes) == 0 || len(kwRunes) > len(lowerText) {
				continue
			}
			for i := 0; i+len(kwRunes) <= len(lowerText); i++ {
				if equalRunes(lowerText[i:i+len(kwRunes)], kwRunes) {
					candidates = append(candidates, candidate{
						start: i, end: i + len(kwRunes), rule: rule, keyword: kw,
					})
					// Continue scanning: the same keyword may occur repeatedly.
				}
			}
		}
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].start != candidates[j].start {
			return candidates[i].start < candidates[j].start
		}
		return (candidates[j].end - candidates[j].start) > (candidates[i].end - candidates[i].start)
	})

	hits := make([]domain.HitFragment, 0)
	lastEnd := -1
	occ := map[string]int{}
	for _, cand := range candidates {
		if cand.start < lastEnd {
			continue
		}
		lastEnd = cand.end
		occKey := cand.rule.ID + "@" + fmt.Sprint(cand.start)
		occ[occKey]++
		ctxStart := cand.start - 12
		if ctxStart < 0 {
			ctxStart = 0
		}
		ctxEnd := cand.end + 12
		if ctxEnd > len(runes) {
			ctxEnd = len(runes)
		}
		suggestion := ""
		if len(cand.rule.SafeReplacements) > 0 {
			suggestion = cand.rule.SafeReplacements[0]
		}
		hits = append(hits, domain.HitFragment{
			ID:          fmt.Sprintf("HIT-%s-%d", cand.rule.ID, cand.start),
			RuleID:      cand.rule.ID,
			RuleVersion: ruleVersion,
			Category:    cand.rule.Category,
			Start:       cand.start,
			End:         cand.end,
			Text:        string(runes[cand.start:cand.end]),
			Matched:     cand.keyword,
			Context:     string(runes[ctxStart:ctxEnd]),
			Editable:    true,
			Suggestion:  suggestion,
		})
	}
	return hits
}

func equalRunes(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// HashOutput computes the integrity hash bound to an original output.
func HashOutput(text, ruleVersion string, hits []domain.HitFragment) string {
	h := sha256.New()
	fmt.Fprintf(h, "text=%s\nruleVersion=%s\n", text, ruleVersion)
	for _, hit := range hits {
		fmt.Fprintf(h, "hit=%s|%s|%d|%d|%s\n", hit.ID, hit.RuleID, hit.Start, hit.End, hit.Text)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// CategoriesOf returns the distinct category codes present in hits, ordered by
// the mock catalog order.
func (m *Mock) CategoriesOf(hits []domain.HitFragment) []string {
	seen := map[string]bool{}
	for _, hit := range hits {
		seen[hit.Category] = true
	}
	out := make([]string, 0, len(seen))
	for _, c := range m.Categories {
		if seen[c.Code] {
			out = append(out, c.Code)
		}
	}
	return out
}
