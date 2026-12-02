package join

import "tablemerge/internal/model"

// EngineResult holds executed-join output and structural checks.
type EngineResult struct {
	Columns          []string
	Rows             []model.Row
	LostLeftRows     int
	LostRightRows    int
	DuplicateGroups  int
	OverriddenFields []string
}

// Execute runs the join and projects rows through the enabled mappings.
// It also reports lost rows, key fan-out duplicate groups and any output
// aliases where right-side values overwrite left-side values (1:1 joins).
func Execute(left, right *model.Table, leftKeys, rightKeys []string, joinType string,
	mappings []model.FieldMapping) EngineResult {

	leftGroups := keyRows(left, leftKeys)
	rightGroups := keyRows(right, rightKeys)
	lc, rc := keyCounts(left, leftKeys), keyCounts(right, rightKeys)

	nullLeft, nullRight := nullKeyRows(left, leftKeys), nullKeyRows(right, rightKeys)
	unmatchedL, unmatchedR := unmatchedCounts(lc, rc)

	res := EngineResult{
		Columns:          outputColumns(mappings),
		OverriddenFields: detectOverrides(left, right, mappings),
		DuplicateGroups:  fanOutGroups(lc, rc),
	}

	seenKeys := map[string]bool{}
	emit := func(lr, rr model.Row) {
		if lr != nil {
			if k, ok := compositeKey(lr, leftKeys); ok {
				seenKeys[k] = true
			}
		}
		if rr != nil {
			if k, ok := compositeKey(rr, rightKeys); ok {
				seenKeys[k] = true
			}
		}
		res.Rows = append(res.Rows, project(lr, rr, mappings))
	}

	for key, lrows := range leftGroups {
		rrows, matched := rightGroups[key]
		if matched {
			for _, lr := range lrows {
				for _, rr := range rrows {
					emit(lr, rr)
				}
			}
			continue
		}
		if joinType == "left" || joinType == "full" {
			for _, lr := range lrows {
				emit(lr, nil)
			}
		}
	}

	if joinType == "right" || joinType == "full" {
		for key, rrows := range rightGroups {
			if _, matched := leftGroups[key]; !matched {
				for _, rr := range rrows {
					emit(nil, rr)
				}
			}
		}
	}

	if joinType == "left" || joinType == "full" {
		for _, lr := range nullLeft {
			emit(lr, nil)
		}
	}
	if joinType == "right" || joinType == "full" {
		for _, rr := range nullRight {
			emit(nil, rr)
		}
	}

	switch joinType {
	case "inner":
		res.LostLeftRows = unmatchedL + len(nullLeft)
		res.LostRightRows = unmatchedR + len(nullRight)
	case "left":
		res.LostRightRows = unmatchedR + len(nullRight)
	case "right":
		res.LostLeftRows = unmatchedL + len(nullLeft)
	}
	return res
}

func nullKeyRows(t *model.Table, cols []string) []model.Row {
	var out []model.Row
	for _, row := range t.Rows {
		if _, ok := compositeKey(row, cols); !ok {
			out = append(out, row)
		}
	}
	return out
}

func fanOutGroups(lc, rc map[string]int) int {
	groups := 0
	for k, n := range lc {
		if m, ok := rc[k]; ok && n*m > 1 {
			groups++
		}
	}
	return groups
}

func outputColumns(mappings []model.FieldMapping) []string {
	var cols []string
	for _, m := range mappings {
		if m.Enabled {
			cols = append(cols, m.OutputAlias)
		}
	}
	return cols
}

// detectOverrides flags aliases carrying both sides' sources where a
// non-null right value overwrites the left value on matched rows.
func detectOverrides(left, right *model.Table, mappings []model.FieldMapping) []string {
	var flagged []string
	for _, m := range mappings {
		if m.LeftSource != "" && m.RightSource != "" && m.Enabled {
			flagged = append(flagged, m.OutputAlias)
		}
	}
	// Same-name columns on both sides are override risks even when the
	// default mapping keeps them under separate prefixed aliases.
	for _, lc := range left.Columns {
		if right.HasColumn(lc.Name) {
			flagged = append(flagged, lc.Name+" (same name on both sides)")
		}
	}
	return flagged
}

func project(lr, rr model.Row, mappings []model.FieldMapping) model.Row {
	out := model.Row{}
	for _, m := range mappings {
		if !m.Enabled {
			continue
		}
		switch {
		case m.LeftSource != "" && (m.RightSource == "" || rr == nil):
			if lr != nil {
				out[m.OutputAlias] = ApplyTransform(lr[m.LeftSource], m.Transform.Kind)
			} else {
				out[m.OutputAlias] = nil
			}
		case m.RightSource != "" && (m.LeftSource == "" || lr == nil):
			if rr != nil {
				out[m.OutputAlias] = ApplyTransform(rr[m.RightSource], m.Transform.Kind)
			} else {
				out[m.OutputAlias] = nil
			}
		case m.LeftSource != "" && m.RightSource != "":
			// Both sides retained under a shared alias: right wins on
			// matched rows, left value is preserved via its own prefixed
			// mapping (DefaultMappings splits collisions separately).
			if rr != nil {
				out[m.OutputAlias] = ApplyTransform(rr[m.RightSource], m.Transform.Kind)
			} else if lr != nil {
				out[m.OutputAlias] = ApplyTransform(lr[m.LeftSource], m.Transform.Kind)
			} else {
				out[m.OutputAlias] = nil
			}
		}
	}
	return out
}
