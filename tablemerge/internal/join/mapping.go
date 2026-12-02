package join

import (
	"sort"
	"strings"

	"tablemerge/internal/model"
)

// DefaultMappings builds initial suggestions. Colliding column names are
// retained from BOTH sides under table-prefixed aliases.
func DefaultMappings(left, right *model.Table) []model.FieldMapping {
	rightNames := map[string]bool{}
	for _, c := range right.Columns {
		rightNames[c.Name] = true
	}
	out := make([]model.FieldMapping, 0, len(left.Columns)+len(right.Columns))
	for _, c := range left.Columns {
		collision := rightNames[c.Name]
		alias := c.Name
		if collision {
			alias = left.Name + "_" + c.Name
		}
		out = append(out, model.FieldMapping{
			OutputAlias: alias, LeftSource: c.Name, Side: "left",
			Enabled: true, Transform: model.Transform{Kind: "none"}, Collision: collision,
		})
	}
	for _, c := range right.Columns {
		collision := left.HasColumn(c.Name)
		alias := c.Name
		side := "right"
		if collision {
			alias = right.Name + "_" + c.Name
			side = "both"
		}
		out = append(out, model.FieldMapping{
			OutputAlias: alias, RightSource: c.Name, Side: side,
			Enabled: true, Transform: model.Transform{Kind: "none"}, Collision: collision,
		})
	}
	return out
}

// RecomputeMappings re-suggests mappings after a key change but never
// overwrites confirmed mappings or their transforms. New columns receive
// fresh suggestions; columns that disappeared keep confirmed entries but
// are disabled.
func RecomputeMappings(left, right *model.Table, existing []model.FieldMapping) []model.FieldMapping {
	suggested := DefaultMappings(left, right)
	byAlias := map[string]model.FieldMapping{}
	for _, m := range existing {
		byAlias[m.OutputAlias] = m
	}

	result := make([]model.FieldMapping, 0, len(suggested)+len(existing))
	seen := map[string]bool{}
	for _, sug := range suggested {
		seen[sug.OutputAlias] = true
		if old, ok := byAlias[sug.OutputAlias]; ok && old.Confirmed {
			result = append(result, old) // confirmed mapping wins entirely
			continue
		}
		result = append(result, sug)
	}
	// Preserve confirmed mappings whose output column vanished after key edit.
	for _, old := range existing {
		if old.Confirmed && !seen[old.OutputAlias] {
			old.Enabled = false
			result = append(result, old)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].OutputAlias < result[j].OutputAlias
	})
	return result
}

// ApplyTransform runs the confirmed value transformation using only
// standard-library string operations.
func ApplyTransform(v any, kind string) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	switch kind {
	case "upper":
		return strings.ToUpper(s)
	case "lower":
		return strings.ToLower(s)
	default:
		return v
	}
}
