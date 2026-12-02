package main

import (
	"encoding/json"
	"net/http"
)

type api struct{ store *Store }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// latestRankingLocked returns the newest ranking with any manual tie
// resolution applied.
func (s *Store) latestRankingLocked() *Ranking {
	if len(s.state.Rankings) == 0 {
		return nil
	}
	r := s.state.Rankings[len(s.state.Rankings)-1]
	if tr, ok := s.state.TieResolutions[r.ID]; ok {
		applyTieResolution(&r, tr)
	}
	return &r
}

func (a *api) handleState(w http.ResponseWriter, r *http.Request) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	writeJSON(w, 200, map[string]any{
		"state":   a.store.state,
		"ranking": a.store.latestRankingLocked(),
	})
}

func (a *api) handleRankings(w http.ResponseWriter, r *http.Request) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	type summary struct {
		ID        string `json:"id"`
		CreatedAt string `json:"createdAt"`
		Trigger   string `json:"trigger"`
		Top       string `json:"top"`
	}
	out := []summary{}
	for _, rk := range a.store.state.Rankings {
		top := ""
		for _, res := range rk.Results {
			if res.Rank == 1 {
				top += res.Name + " "
			}
		}
		out = append(out, summary{rk.ID, rk.CreatedAt, rk.Trigger, top})
	}
	writeJSON(w, 200, out)
}

func (a *api) handleWeights(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Weights map[string]float64 `json:"weights"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid body")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	for i := range a.store.state.Metrics {
		if wgt, ok := req.Weights[a.store.state.Metrics[i].ID]; ok && wgt >= 0 {
			a.store.state.Metrics[i].Weight = wgt
		}
	}
	rk, err := computeRanking(a.store.state, "weights")
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	a.store.state.Rankings = append(a.store.state.Rankings, rk)
	if err := a.store.saveLocked(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, a.store.latestRankingLocked())
}

// handleFx refreshes exchange rates. Only suppliers quoting in the refreshed
// currencies see their normalized cost change; manual conclusions and tie
// resolutions are stored separately and never touched here.
func (a *api) handleFx(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid body")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	for cur, rate := range req.Rates {
		if rate > 0 {
			a.store.state.FxRates[cur] = rate
		}
	}
	affected := map[string]bool{}
	for _, sup := range a.store.state.Suppliers {
		if _, ok := req.Rates[sup.Quote.Currency]; ok {
			affected[sup.ID] = true
		}
	}
	rk, err := computeRanking(a.store.state, "fx")
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	a.store.state.Rankings = append(a.store.state.Rankings, rk)
	if err := a.store.saveLocked(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"ranking":   a.store.latestRankingLocked(),
		"affected":  affected,
		"unchanged": a.store.state.Conclusions, // proof: conclusions untouched
	})
}

func (a *api) handleConclusion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SupplierID string `json:"supplierId"`
		Text       string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.SupplierID == "" {
		writeErr(w, 400, "invalid body")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	a.store.state.Conclusions[req.SupplierID] = Conclusion{
		SupplierID: req.SupplierID,
		Text:       req.Text,
		UpdatedAt:  nowISO(),
	}
	if err := a.store.saveLocked(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, a.store.state.Conclusions[req.SupplierID])
}

func (a *api) handleTie(w http.ResponseWriter, r *http.Request) {
	var req TieResolution
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RankingID == "" {
		writeErr(w, 400, "invalid body")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	a.store.state.TieResolutions[req.RankingID] = req
	if err := a.store.saveLocked(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, a.store.latestRankingLocked())
}

// handleSnapshot persists a comparison snapshot with recommendation reasons
// and locally mocked risk summaries to data/snapshots/.
func (a *api) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Recommended []string          `json:"recommended"`
		Reasons     map[string]string `json:"reasons"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid body")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	rk := a.store.latestRankingLocked()
	if rk == nil {
		writeErr(w, 409, "尚无排名,请先调整权重生成排名")
		return
	}
	snap := Snapshot{
		ID:            newID("snap"),
		CreatedAt:     nowISO(),
		RankingID:     rk.ID,
		Weights:       rk.Weights,
		Recommended:   req.Recommended,
		Reasons:       req.Reasons,
		RiskSummaries: map[string]string{},
		Results:       rk.Results,
	}
	for _, res := range rk.Results {
		snap.RiskSummaries[res.SupplierID] = riskSummary(a.store.state, res)
	}
	name, err := a.store.saveSnapshotLocked(snap)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"file": name, "snapshot": snap})
}
