// Package join implements table join analysis and execution using only
// the Go 1.24 standard library.
package join

import (
	"fmt"
	"strings"

	"tablemerge/internal/model"
)

// compositeKey renders a join key. ok is false when any component is
// NULL: SQL NULL keys never match anything.
func compositeKey(row model.Row, cols []string) (string, bool) {
	parts := make([]string, len(cols))
	for i, c := range cols {
		v, ok := row[c]
		if !ok || v == nil {
			return "", false
		}
		parts[i] = fmt.Sprintf("%v", v)
	}
	return strings.Join(parts, "\x00"), true
}

// KeyStats computes uniqueness statistics for a key on a table.
func KeyStats(t *model.Table, cols []string) model.KeyStats {
	stats := model.KeyStats{Columns: append([]string(nil), cols...), TotalRows: len(t.Rows)}
	counts := map[string]int{}
	for _, row := range t.Rows {
		key, ok := compositeKey(row, cols)
		if !ok {
			stats.NullRows++
			continue
		}
		counts[key]++
	}
	stats.DistinctKeys = len(counts)
	stats.Unique = true
	stats.MaxFanOut = 1
	for _, n := range counts {
		if n > 1 {
			stats.DupeGroups++
			stats.Unique = false
			if n > stats.MaxFanOut {
				stats.MaxFanOut = n
			}
		}
	}
	return stats
}

func keyCounts(t *model.Table, cols []string) map[string]int {
	counts := map[string]int{}
	for _, row := range t.Rows {
		if key, ok := compositeKey(row, cols); ok {
			counts[key]++
		}
	}
	return counts
}

func keyRows(t *model.Table, cols []string) map[string][]model.Row {
	groups := map[string][]model.Row{}
	for _, row := range t.Rows {
		if key, ok := compositeKey(row, cols); ok {
			groups[key] = append(groups[key], row)
		}
	}
	return groups
}
