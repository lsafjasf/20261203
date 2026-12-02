package gen

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// Engine binds contracts, the mock provider and the store.
type Engine struct {
	Store    *Store
	Provider MockProvider
	// DedupedLastRun records how many candidates were dropped by the
	// pre-generation dedup check, per contract, for the coverage view.
	DedupedLastRun map[string]int
}

func NewEngine(s *Store) *Engine {
	return &Engine{Store: s, DedupedLastRun: map[string]int{}}
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// GenerateResult summarizes one generation run.
type GenerateResult struct {
	ContractID string   `json:"contractId"`
	Created    []string `json:"created"`
	Revived    []string `json:"revived"`
	Retried    []string `json:"retried"`
	Deduped    int      `json:"deduped"`
	Failed     []string `json:"failed"`
	Skipped    int      `json:"skippedManual"`
}

// Generate runs pre-generation checks (assertion dedup against existing
// coverage) and materializes mock candidates. Cases previously marked
// failed are retried; manually edited cases are never touched. A flaky
// mock fails only the boundary candidates on the first attempt, so a
// partial failure is retryable without regenerating the rest.
func (e *Engine) Generate(contractID string) (*GenerateResult, error) {
	e.Store.mu.Lock()
	defer e.Store.mu.Unlock()

	c, ok := e.Store.Contracts[contractID]
	if !ok {
		return nil, fmt.Errorf("contract %q not found", contractID)
	}
	res := &GenerateResult{ContractID: contractID}
	snap := Snapshot(c)
	existing := ExistingAssertionKeys(e.Store, contractID)

	// Stale cases indexed by assertion key: an identical candidate revives
	// the stale case instead of being deduped away, unless the case was
	// manually edited.
	staleByKey := map[string]*TestCase{}
	for _, tc := range e.Store.Cases {
		if tc.ContractID == contractID && tc.Status == StatusStale {
			staleByKey[AssertionKey(tc.Assertions)] = tc
		}
	}

	// Retry previously failed cases first.
	for _, tc := range e.Store.OrderedCases() {
		if tc.ContractID != contractID || tc.Status != StatusFailed {
			continue
		}
		if tc.ManualEdited {
			res.Skipped++
			continue
		}
		if c.MockFlaky && tc.Source == SourceBoundary && tc.Attempts == 0 {
			tc.Attempts++
			tc.LastError = "local mock unavailable for boundary candidates"
			tc.UpdatedAt = now()
			res.Failed = append(res.Failed, tc.ID)
			continue
		}
		tc.Status = StatusActive
		tc.ContractSnapshot = snap
		tc.LastError = ""
		tc.Attempts++
		tc.UpdatedAt = now()
		res.Retried = append(res.Retried, tc.ID)
	}

	// Fresh candidates, deduped against existing assertions.
	deduped := 0
	for _, cand := range e.Provider.Candidates(c) {
		key := AssertionKey(cand.Assertions)
		if stale, ok := staleByKey[key]; ok && !stale.ManualEdited {
			stale.Status = StatusActive
			stale.ContractSnapshot = snap
			stale.Title = cand.Title
			stale.FieldsCovered = cand.FieldsCovered
			stale.UpdatedAt = now()
			res.Revived = append(res.Revived, stale.ID)
			delete(staleByKey, key)
			continue
		}
		if existing[key] {
			deduped++
			continue
		}
		id := fmt.Sprintf("tc-%s-%s", contractID, key[:8])
		if _, dup := e.Store.Cases[id]; dup {
			deduped++
			continue
		}
		tc := &TestCase{
			ID:               id,
			ContractID:       contractID,
			ContractSnapshot: snap,
			Source:           cand.Source,
			Title:            cand.Title,
			Assertions:       cand.Assertions,
			FieldsCovered:    cand.FieldsCovered,
			Status:           StatusActive,
			CreatedAt:        now(),
			UpdatedAt:        now(),
		}
		if c.MockFlaky && cand.Source == SourceBoundary {
			tc.Status = StatusFailed
			tc.Attempts = 1
			tc.LastError = "local mock unavailable for boundary candidates"
			res.Failed = append(res.Failed, tc.ID)
		} else {
			res.Created = append(res.Created, tc.ID)
		}
		existing[key] = true
		e.Store.AddCase(tc)
	}

	e.DedupedLastRun[contractID] = deduped
	res.Deduped = deduped
	sort.Strings(res.Created)
	sort.Strings(res.Revived)
	sort.Strings(res.Retried)
	sort.Strings(res.Failed)
	if err := e.Store.SaveCases(); err != nil {
		return nil, err
	}
	return res, nil
}

// UpsertContract creates or updates a contract. On interface change
// (snapshot differs), only cases bound to this contract are marked stale;
// manually edited cases keep their content but are flagged stale too so
// the user decides. Returns whether the snapshot changed.
func (e *Engine) UpsertContract(c *Contract) (staleMarked int, changed bool, err error) {
	e.Store.mu.Lock()
	defer e.Store.mu.Unlock()

	old, exists := e.Store.Contracts[c.ID]
	e.Store.Contracts[c.ID] = c
	newSnap := Snapshot(c)
	if exists && Snapshot(old) == newSnap {
		return 0, false, e.Store.SaveContracts()
	}
	if exists {
		for _, tc := range e.Store.Cases {
			if tc.ContractID == c.ID && tc.Status == StatusActive {
				tc.Status = StatusStale
				tc.UpdatedAt = now()
				staleMarked++
			}
		}
	}
	if err := e.Store.SaveContracts(); err != nil {
		return 0, false, err
	}
	if staleMarked > 0 {
		err = e.Store.SaveCases()
	}
	return staleMarked, exists, err
}

// MarkManual flags a case as manually edited and applies the user's new
// assertions/title. Reruns of generation never overwrite such cases.
func (e *Engine) MarkManual(caseID, title string, assertions []string) error {
	e.Store.mu.Lock()
	defer e.Store.mu.Unlock()

	tc, ok := e.Store.Cases[caseID]
	if !ok {
		return fmt.Errorf("case %q not found", caseID)
	}
	if title != "" {
		tc.Title = title
	}
	if assertions != nil {
		tc.Assertions = assertions
	}
	tc.ManualEdited = true
	tc.Source = SourceManual
	if tc.Status == StatusFailed {
		tc.Status = StatusActive
		tc.LastError = ""
	}
	tc.UpdatedAt = now()
	return e.Store.SaveCases()
}

// DeleteContract removes a contract and its cases.
func (e *Engine) DeleteContract(contractID string) error {
	e.Store.mu.Lock()
	defer e.Store.mu.Unlock()
	if _, ok := e.Store.Contracts[contractID]; !ok {
		return errors.New("contract not found")
	}
	delete(e.Store.Contracts, contractID)
	for id, tc := range e.Store.Cases {
		if tc.ContractID == contractID {
			delete(e.Store.Cases, id)
		}
	}
	if err := e.Store.SaveContracts(); err != nil {
		return err
	}
	return e.Store.SaveCases()
}
