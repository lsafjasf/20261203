package main

import (
	"fmt"
	"math"
	"sort"
)

var periodsPerYear = map[string]float64{"month": 12, "quarter": 4, "year": 1}

// annualizedCost converts a quote to the base currency on a yearly basis,
// unifying currency and tax period.
func annualizedCost(q Quote, fx map[string]float64, base string) (float64, error) {
	rate, ok := fx[q.Currency]
	if !ok {
		return 0, fmt.Errorf("缺少汇率: %s", q.Currency)
	}
	if _, ok := fx[base]; !ok && base != "" {
		// base itself is implicit 1.0 if absent
	}
	periods, ok := periodsPerYear[q.TaxPeriod]
	if !ok {
		return 0, fmt.Errorf("未知税期: %s", q.TaxPeriod)
	}
	return q.Amount * periods * rate, nil
}

func missingQualifications(s Supplier, required []string) []string {
	have := map[string]bool{}
	for _, q := range s.Qualifications {
		have[q] = true
	}
	var missing []string
	for _, r := range required {
		if !have[r] {
			missing = append(missing, r)
		}
	}
	return missing
}

// findMetric returns the reported value only when the indicator version
// matches the current definition version.
func findMetric(s Supplier, m MetricDef) (float64, bool, string) {
	found := false
	var stale string
	for _, v := range s.Metrics {
		if v.MetricID != m.ID {
			continue
		}
		if v.Version == m.Version {
			return v.Value, true, ""
		}
		found = true
		stale = v.Version
	}
	if found {
		return 0, false, fmt.Sprintf("指标版本不一致(报告:%s,要求:%s)", stale, m.Version)
	}
	return 0, false, "指标缺失"
}

// computeRanking scores every supplier. Missing or version-mismatched metrics
// are marked not-comparable and never filled with default scores; the total is
// computed over comparable metrics only, with weights renormalized.
func computeRanking(st State, trigger string) (Ranking, error) {
	results := make([]SupplierResult, 0, len(st.Suppliers))

	// First pass: build cells and collect comparable raw values per metric.
	rawByMetric := map[string][]float64{}
	for _, sup := range st.Suppliers {
		res := SupplierResult{
			SupplierID:   sup.ID,
			Name:         sup.Name,
			MissingQuals: missingQualifications(sup, st.RequiredQuals),
		}
		res.Qualified = len(res.MissingQuals) == 0

		if cost, err := annualizedCost(sup.Quote, st.FxRates, st.BaseCurrency); err == nil {
			c := cost
			res.AnnualCost = &c
			rawByMetric["price"] = append(rawByMetric["price"], c)
		}

		for _, m := range st.Metrics {
			cell := Cell{MetricID: m.ID}
			if m.ID == "price" {
				if res.AnnualCost != nil {
					cell.Comparable = true
					v := *res.AnnualCost
					cell.Raw = &v
				} else {
					cell.Comparable = false
					cell.Reason = "报价无法归一(缺汇率或税期未知)"
				}
			} else if v, ok, reason := findMetric(sup, m); ok {
				cell.Comparable = true
				val := v
				cell.Raw = &val
				rawByMetric[m.ID] = append(rawByMetric[m.ID], v)
			} else {
				cell.Comparable = false
				cell.Reason = reason
				res.HasMissing = true
			}
			res.Cells = append(res.Cells, cell)
		}
		results = append(results, res)
	}

	// Min/max per metric across comparable suppliers.
	minMax := map[string][2]float64{}
	for id, vals := range rawByMetric {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, v := range vals {
			lo = math.Min(lo, v)
			hi = math.Max(hi, v)
		}
		minMax[id] = [2]float64{lo, hi}
	}

	// Second pass: normalize cells and compute totals.
	for i := range results {
		var sum, wsum float64
		for j := range results[i].Cells {
			cell := &results[i].Cells[j]
			if !cell.Comparable {
				continue
			}
			var def *MetricDef
			for k := range st.Metrics {
				if st.Metrics[k].ID == cell.MetricID {
					def = &st.Metrics[k]
					break
				}
			}
			if def == nil {
				continue
			}
			mm := minMax[cell.MetricID]
			var score float64
			if mm[1]-mm[0] < 1e-9 {
				score = 100 // all comparable values identical
			} else if def.Direction == "low" {
				score = (mm[1] - *cell.Raw) / (mm[1] - mm[0]) * 100
			} else {
				score = (*cell.Raw - mm[0]) / (mm[1] - mm[0]) * 100
			}
			cell.Score = &score
			sum += score * def.Weight
			wsum += def.Weight
		}
		if wsum > 0 {
			total := sum / wsum // renormalize over comparable metrics only
			results[i].TotalScore = &total
		}
	}

	assignRanks(results)

	r := Ranking{
		ID:        newID("rank"),
		CreatedAt: nowISO(),
		Trigger:   trigger,
		Weights:   map[string]float64{},
		Results:   results,
	}
	for _, m := range st.Metrics {
		r.Weights[m.ID] = m.Weight
	}
	return r, nil
}

// assignRanks sorts by total score (unscored suppliers last) and assigns
// competition ranks; equal totals share a rank and are flagged as tied.
func assignRanks(results []SupplierResult) {
	sort.SliceStable(results, func(i, j int) bool {
		a, b := results[i].TotalScore, results[j].TotalScore
		if a == nil && b == nil {
			return results[i].SupplierID < results[j].SupplierID
		}
		if a == nil {
			return false
		}
		if b == nil {
			return true
		}
		if math.Abs(*a-*b) < 1e-9 {
			return results[i].SupplierID < results[j].SupplierID
		}
		return *a > *b
	})
	rank := 0
	for i := range results {
		if results[i].TotalScore == nil {
			results[i].Rank = 0 // not ranked
			continue
		}
		if i == 0 || results[i-1].TotalScore == nil ||
			math.Abs(*results[i].TotalScore-*results[i-1].TotalScore) > 1e-9 {
			rank = i + 1
		}
		results[i].Rank = rank
	}
	// Flag ties.
	count := map[int]int{}
	for _, r := range results {
		if r.Rank > 0 {
			count[r.Rank]++
		}
	}
	for i := range results {
		results[i].Tied = count[results[i].Rank] > 1
	}
}

// applyTieResolution reorders tied suppliers per the manual resolution,
// keeping their shared rank intact.
func applyTieResolution(r *Ranking, tr TieResolution) {
	pos := map[string]int{}
	for i, id := range tr.Order {
		pos[id] = i
	}
	sort.SliceStable(r.Results, func(i, j int) bool {
		a, b := r.Results[i], r.Results[j]
		if a.Rank != b.Rank || !a.Tied {
			return a.Rank < b.Rank
		}
		pa, oka := pos[a.SupplierID]
		pb, okb := pos[b.SupplierID]
		if oka && okb {
			return pa < pb
		}
		if oka != okb {
			return oka
		}
		return a.SupplierID < b.SupplierID
	})
}
