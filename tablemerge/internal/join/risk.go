package join

import "tablemerge/internal/model"

// InferRelationship derives cardinality from key uniqueness and
// declared PK candidates. A conflict is raised when observed uniqueness
// contradicts a claimed primary-key join.
func InferRelationship(left, right *model.Table, leftKeys, rightKeys []string) model.Relationship {
	ls := KeyStats(left, leftKeys)
	rs := KeyStats(right, rightKeys)
	rel := model.Relationship{LeftUnique: ls.Unique, RightUnique: rs.Unique}

	claimedLeftPK := isPKCandidate(left, leftKeys)
	claimedRightPK := isPKCandidate(right, rightKeys)
	if claimedLeftPK && !ls.Unique {
		rel.Conflicted = true
		rel.ConflictMsg = "left key is declared a primary-key candidate but contains duplicate or NULL values"
	}
	if claimedRightPK && !rs.Unique {
		rel.Conflicted = true
		rel.ConflictMsg = "right key is declared a primary-key candidate but contains duplicate or NULL values"
	}

	switch {
	case ls.Unique && rs.Unique:
		rel.Cardinality = "1:1"
	case ls.Unique && !rs.Unique:
		rel.Cardinality = "1:N"
	case !ls.Unique && rs.Unique:
		rel.Cardinality = "N:1"
	default:
		rel.Cardinality = "N:M"
	}
	return rel
}

func isPKCandidate(t *model.Table, cols []string) bool {
	for _, cand := range t.PKCandidates {
		if sameColumns(cand, cols) {
			return true
		}
	}
	return false
}

func sameColumns(a, b []string) bool {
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

// Analyze returns key statistics and per-join-type loss/duplication risk.
func Analyze(left, right *model.Table, leftKeys, rightKeys []string) model.Suggestion {
	ls := KeyStats(left, leftKeys)
	rs := KeyStats(right, rightKeys)
	rel := InferRelationship(left, right, leftKeys, rightKeys)

	lc := keyCounts(left, leftKeys)
	rc := keyCounts(right, rightKeys)

	unmatchedL, unmatchedR := unmatchedCounts(lc, rc)
	maxFan := 1
	for k, n := range lc {
		if m, ok := rc[k]; ok && n*m > maxFan {
			maxFan = n * m
		}
	}

	sug := model.Suggestion{
		LeftKey: ls, RightKey: rs, Relationship: rel,
		LeftName: left.Name, RightName: right.Name,
	}
	for _, jt := range []string{"inner", "left", "right", "full"} {
		sug.Risks = append(sug.Risks, buildRisk(jt, left, right, ls, rs, unmatchedL, unmatchedR, maxFan, lc, rc))
	}
	return sug
}

func unmatchedCounts(lc, rc map[string]int) (unmatchedL, unmatchedR int) {
	for k, n := range lc {
		if _, ok := rc[k]; !ok {
			unmatchedL += n
		}
	}
	for k, n := range rc {
		if _, ok := lc[k]; !ok {
			unmatchedR += n
		}
	}
	return
}

func buildRisk(jt string, left, right *model.Table, ls, rs model.KeyStats,
	unmatchedL, unmatchedR, maxFan int, lc, rc map[string]int) model.JoinRisk {

	risk := model.JoinRisk{
		JoinType:        jt,
		NullKeyLeftRows: ls.NullRows, NullKeyRightRows: rs.NullRows,
		MaxFanOut: maxFan,
	}
	matchedPairs := 0
	for k, n := range lc {
		if m, ok := rc[k]; ok {
			matchedPairs += n * m
		}
	}

	switch jt {
	case "inner":
		risk.LostLeftRows, risk.LostRightRows = unmatchedL+ls.NullRows, unmatchedR+rs.NullRows
		risk.OutputRows = matchedPairs
	case "left":
		risk.LostLeftRows = 0
		risk.LostRightRows = unmatchedR + rs.NullRows
		risk.OutputRows = matchedPairs + unmatchedL + ls.NullRows
	case "right":
		risk.LostLeftRows = unmatchedL + ls.NullRows
		risk.LostRightRows = 0
		risk.OutputRows = matchedPairs + unmatchedR + rs.NullRows
	case "full":
		risk.LostLeftRows, risk.LostRightRows = 0, 0
		risk.OutputRows = matchedPairs + unmatchedL + ls.NullRows + unmatchedR + rs.NullRows
	}

	if len(left.Rows) > 0 {
		risk.LossPctLeft = pct(risk.LostLeftRows, len(left.Rows))
	}
	if len(right.Rows) > 0 {
		risk.LossPctRight = pct(risk.LostRightRows, len(right.Rows))
	}

	if ls.NullRows > 0 || rs.NullRows > 0 {
		risk.Warnings = append(risk.Warnings, "NULL join keys never match and behave as lost rows for inner/right or inner/left joins")
	}
	if maxFan > 1 {
		risk.Warnings = append(risk.Warnings, "non-unique join keys fan rows out and create duplicate output records")
	}
	if risk.LostLeftRows > 0 || risk.LostRightRows > 0 {
		risk.Warnings = append(risk.Warnings, "unmatched rows are dropped for this join type")
	}
	return risk
}

func pct(part, total int) float64 {
	return float64(part) * 100 / float64(total)
}
