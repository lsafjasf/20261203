package main

import (
	"fmt"
	"sort"
	"time"
)

// computeImpacts propagates a change along role -> process -> config.
// Assets are deduplicated by config: roles sharing a config merge into
// one item with multiple sources. Missing mappings produce gaps.
func computeImpacts(change Change, mv MappingVersion) ([]ImpactItem, []Gap) {
	byRole := map[string][]MappingEntry{}
	for _, e := range mv.Entries {
		byRole[e.Role] = append(byRole[e.Role], e)
	}
	items := map[string]*ImpactItem{}
	var order []string
	var gaps []Gap
	now := time.Now().UTC()
	for _, role := range change.Roles {
		entries := byRole[role]
		if len(entries) == 0 {
			gaps = append(gaps, Gap{
				ID:       gapID(change.ID, "role_unmapped", role, ""),
				ChangeID: change.ID,
				Kind:     "role_unmapped",
				Role:     role,
				Status:   "open",
			})
			continue
		}
		for _, e := range entries {
			if e.Config == "" {
				gaps = append(gaps, Gap{
					ID:       gapID(change.ID, "config_missing", role, e.Process),
					ChangeID: change.ID,
					Kind:     "config_missing",
					Role:     role,
					Process:  e.Process,
					Status:   "open",
				})
				continue
			}
			key := change.ID + "|" + e.Config
			it, ok := items[key]
			if !ok {
				it = &ImpactItem{
					Key:       key,
					ChangeID:  change.ID,
					Config:    e.Config,
					Asset:     e.Asset,
					MappingV:  mv.Version,
					CreatedAt: now,
				}
				items[key] = it
				order = append(order, key)
			}
			it.Sources = append(it.Sources, ImpactSource{Role: e.Role, Process: e.Process})
		}
	}
	out := make([]ImpactItem, 0, len(order))
	for _, k := range order {
		out = append(out, *items[k])
	}
	sort.Slice(gaps, func(i, j int) bool { return gaps[i].ID < gaps[j].ID })
	return out, gaps
}

func gapID(changeID, kind, role, process string) string {
	return fmt.Sprintf("%s|%s|%s|%s", changeID, kind, role, process)
}

// mergeGaps recomputes gaps for a change but never overwrites gaps that
// were confirmed as exceptions: confirmed records are preserved as-is,
// and an identical recomputed gap keeps its confirmed status.
// Gaps belonging to other changes are kept untouched.
func mergeGaps(existing, recomputed []Gap, changeID string) []Gap {
	others := make([]Gap, 0, len(existing))
	kept := map[string]Gap{}
	for _, g := range existing {
		if g.ChangeID != changeID {
			others = append(others, g)
			continue
		}
		if g.Status == "confirmed_exception" {
			kept[g.ID] = g
		}
	}
	merged := make([]Gap, 0, len(others)+len(recomputed)+len(kept))
	merged = append(merged, others...)
	seen := map[string]bool{}
	for _, g := range recomputed {
		if c, ok := kept[g.ID]; ok {
			merged = append(merged, c)
		} else {
			merged = append(merged, g)
		}
		seen[g.ID] = true
	}
	for id, g := range kept {
		if !seen[id] {
			merged = append(merged, g)
		}
	}
	sort.Slice(merged, func(i, j int) bool { return merged[i].ID < merged[j].ID })
	return merged
}

// mergeImpacts replaces items of one change with recomputed ones,
// keeping items of other changes untouched.
func mergeImpacts(existing, recomputed []ImpactItem, changeID string) []ImpactItem {
	out := make([]ImpactItem, 0, len(existing)+len(recomputed))
	for _, it := range existing {
		if it.ChangeID != changeID {
			out = append(out, it)
		}
	}
	return append(out, recomputed...)
}

// openBlockers returns human-readable blockers for release.
func openBlockers(gaps []Gap, changeID string) []string {
	var out []string
	for _, g := range gaps {
		if g.ChangeID != changeID || g.Status != "open" {
			continue
		}
		switch g.Kind {
		case "role_unmapped":
			out = append(out, fmt.Sprintf("角色 %q 缺少映射", g.Role))
		case "config_missing":
			out = append(out, fmt.Sprintf("角色 %q 流程 %q 缺少系统配置映射", g.Role, g.Process))
		}
	}
	sort.Strings(out)
	return out
}
