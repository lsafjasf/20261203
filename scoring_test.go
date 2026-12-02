package main

import "testing"

func testState() State {
	return State{
		BaseCurrency:  "CNY",
		RequiredQuals: []string{"ISO9001"},
		Metrics: []MetricDef{
			{ID: "price", Name: "年化成本", Version: "v2", Direction: "low", Weight: 0.5},
			{ID: "service", Name: "服务", Version: "v2", Direction: "high", Weight: 0.5},
		},
		Suppliers: []Supplier{
			{ID: "A", Name: "A", Quote: Quote{Amount: 100, Currency: "CNY", TaxPeriod: "year"},
				Qualifications: []string{"ISO9001"},
				Metrics:        []MetricValue{{MetricID: "service", Version: "v2", Value: 80}}},
			{ID: "B", Name: "B", Quote: Quote{Amount: 100, Currency: "CNY", TaxPeriod: "year"},
				Qualifications: []string{"ISO9001"},
				Metrics:        []MetricValue{{MetricID: "service", Version: "v2", Value: 80}}},
			{ID: "C", Name: "C", Quote: Quote{Amount: 50, Currency: "USD", TaxPeriod: "month"},
				Qualifications: []string{"ISO9001"},
				Metrics:        []MetricValue{{MetricID: "service", Version: "v1", Value: 99}}},
		},
		FxRates:        map[string]float64{"CNY": 1, "USD": 7},
		Conclusions:    map[string]Conclusion{},
		TieResolutions: map[string]TieResolution{},
	}
}

func TestMissingMetricNotDefaultFilled(t *testing.T) {
	rk, err := computeRanking(testState(), "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rk.Results {
		if r.SupplierID != "C" {
			continue
		}
		if !r.HasMissing {
			t.Error("C should be flagged hasMissing")
		}
		for _, c := range r.Cells {
			if c.MetricID == "service" {
				if c.Comparable || c.Score != nil {
					t.Error("stale-version metric must be not-comparable with nil score")
				}
			}
		}
		// Total must come from price only (weight renormalized), not a padded default.
		if r.TotalScore == nil || *r.TotalScore != 0 {
			t.Errorf("C total = %v, want 0 (worst price only, no default fill)", r.TotalScore)
		}
	}
}

func TestTiesShareRankAndManualOrderApplies(t *testing.T) {
	rk, err := computeRanking(testState(), "test")
	if err != nil {
		t.Fatal(err)
	}
	var a, b *SupplierResult
	for i := range rk.Results {
		switch rk.Results[i].SupplierID {
		case "A":
			a = &rk.Results[i]
		case "B":
			b = &rk.Results[i]
		}
	}
	if a.Rank != b.Rank || !a.Tied || !b.Tied {
		t.Fatalf("A and B should tie, got ranks %d/%d", a.Rank, b.Rank)
	}
	applyTieResolution(&rk, TieResolution{RankingID: rk.ID, Order: []string{"B", "A"}})
	if rk.Results[0].SupplierID != "B" {
		t.Errorf("manual tie order not applied, first = %s", rk.Results[0].SupplierID)
	}
	if rk.Results[0].Rank != rk.Results[1].Rank {
		t.Error("tie resolution must keep shared rank")
	}
}

func TestFxRefreshScopesCostChanges(t *testing.T) {
	st := testState()
	before, _ := computeRanking(st, "test")
	costOf := func(rk Ranking, id string) float64 {
		for _, r := range rk.Results {
			if r.SupplierID == id {
				return *r.AnnualCost
			}
		}
		return -1
	}
	st.FxRates["USD"] = 14 // only USD refreshed
	after, _ := computeRanking(st, "fx")
	if costOf(before, "A") != costOf(after, "A") || costOf(before, "B") != costOf(after, "B") {
		t.Error("CNY suppliers must be unaffected by USD rate refresh")
	}
	if costOf(after, "C") != 50*12*14 {
		t.Errorf("C annual cost = %v, want %v", costOf(after, "C"), 50*12*14.0)
	}
}

func TestOldRankingsPreservedOnRecompute(t *testing.T) {
	st := testState()
	r1, _ := computeRanking(st, "seed")
	st.Rankings = append(st.Rankings, r1)
	st.Metrics[0].Weight = 0.9
	r2, _ := computeRanking(st, "weights")
	st.Rankings = append(st.Rankings, r2)
	if len(st.Rankings) != 2 || st.Rankings[0].ID != r1.ID {
		t.Error("old ranking must be kept in history")
	}
}
