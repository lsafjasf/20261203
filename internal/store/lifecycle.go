package store

import (
	"fmt"
	"time"

	"configregression/internal/engine"
)

// CurrentEpoch returns the active release epoch. The epoch advances whenever
// a rollback happens, which partitions valid from stale results.
func (s *Store) CurrentEpoch() (int, error) {
	state, err := s.readState()
	if err != nil {
		return 0, err
	}
	return state.Epoch, nil
}

// CreateRollbackPoint records a configuration the system can return to. The
// baseline epoch is the last epoch whose results remain trustworthy; every
// candidate run created after it is invalidated when the rollback fires.
func (s *Store) CreateRollbackPoint(scenarioID, fingerprint, note string, baselineEpoch int, affected []string) (*RollbackPoint, error) {
	state, err := s.readState()
	if err != nil {
		return nil, err
	}
	point := RollbackPoint{
		ID:                fmt.Sprintf("rb-%d-%d", state.Epoch, len(state.RollbackPoints)+1),
		ScenarioID:        scenarioID,
		AffectedScenarios: append([]string(nil), affected...),
		Fingerprint:       fingerprint,
		Epoch:             state.Epoch,
		BaselineEpoch:     baselineEpoch,
		Note:              note,
		CreatedAt:         time.Now().UTC(),
	}
	state.RollbackPoints = append(state.RollbackPoints, point)
	if err := s.writeState(state); err != nil {
		return nil, err
	}
	return &point, nil
}

// ListRollbackPoints returns every rollback point for a scenario.
func (s *Store) ListRollbackPoints(scenarioID string) ([]RollbackPoint, error) {
	state, err := s.readState()
	if err != nil {
		return nil, err
	}
	points := make([]RollbackPoint, 0)
	for _, point := range state.RollbackPoints {
		if point.ScenarioID == scenarioID {
			points = append(points, point)
		}
	}
	return points, nil
}

// Rollback advances the epoch and invalidates every run created in epochs
// after the rollback point. Old run files stay on disk for audit, but their
// indexed status flips to INVALIDATED so they can never be reused.
func (s *Store) Rollback(pointID string) (*RollbackPoint, error) {
	state, err := s.readState()
	if err != nil {
		return nil, err
	}
	var target *RollbackPoint
	for index := range state.RollbackPoints {
		if state.RollbackPoints[index].ID == pointID {
			target = &state.RollbackPoints[index]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("store: rollback point %q not found", pointID)
	}

	entries, err := s.listRunFiles()
	if err != nil {
		return nil, err
	}
	invalidated := 0
	for _, runID := range entries {
		record, err := s.GetRun(runID)
		if err != nil {
			return nil, err
		}
		affected := len(target.AffectedScenarios) == 0 || contains(target.AffectedScenarios, record.ScenarioID)
		if affected && record.Epoch > target.BaselineEpoch {
			state.RunStatus[runID] = engine.StatusInvalidated
			invalidated++
		}
	}
	state.Epoch++
	for index := range state.Releases {
		if len(target.AffectedScenarios) == 0 || contains(target.AffectedScenarios, state.Releases[index].ScenarioID) {
			state.Releases[index].Active = false
		}
	}
	if err := s.writeState(state); err != nil {
		return nil, err
	}
	_ = invalidated
	return target, nil
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

// ReusableRun returns a still-valid PASS run for the fingerprint inside the
// current epoch. Invalidated or wrong-epoch results are rejected so a
// re-release after rollback cannot silently reuse stale evidence.
func (s *Store) ReusableRun(scenarioID, fingerprint string) (*engine.RunRecord, error) {
	state, err := s.readState()
	if err != nil {
		return nil, err
	}
	entries, err := s.listRunFiles()
	if err != nil {
		return nil, err
	}
	var fallback *engine.RunRecord
	for _, runID := range entries {
		record, err := s.GetRun(runID)
		if err != nil {
			return nil, err
		}
		if record.ScenarioID != scenarioID || record.CandidateFingerprint != fingerprint {
			continue
		}
		if state.RunStatus[runID] == engine.StatusInvalidated ||
			record.Status == engine.StatusInvalidated {
			continue
		}
		if record.Epoch != state.Epoch {
			continue
		}
		if record.Verdict == engine.VerdictPass {
			return record, nil
		}
		if fallback == nil {
			fallback = record
		}
	}
	if fallback != nil {
		return nil, fmt.Errorf("%w: fingerprint matched run %s but verdict is %s",
			ErrNoReusableRun, fallback.ID, fallback.Verdict)
	}
	return nil, fmt.Errorf("%w: scenario=%s", ErrNoReusableRun, scenarioID)
}

// Publish records a release. Reuse is only allowed for an explicitly
// validated current-epoch run; otherwise a fresh run id must be supplied.
func (s *Store) Publish(scenarioID, fingerprint, runID string, reused bool) (*Release, error) {
	state, err := s.readState()
	if err != nil {
		return nil, err
	}
	if reused {
		record, err := s.ReusableRun(scenarioID, fingerprint)
		if err != nil {
			return nil, err
		}
		runID = record.ID
	} else {
		record, err := s.GetRun(runID)
		if err != nil {
			return nil, err
		}
		if record.Status == engine.StatusInvalidated {
			return nil, fmt.Errorf("%w: run %s", ErrRunInvalidated, runID)
		}
		if record.Epoch != state.Epoch {
			return nil, fmt.Errorf("%w: run %s belongs to epoch %d, current epoch is %d",
				ErrRunInvalidated, runID, record.Epoch, state.Epoch)
		}
	}
	release := Release{
		ID:           fmt.Sprintf("rel-%d-%d", state.Epoch, len(state.Releases)+1),
		ScenarioID:   scenarioID,
		Epoch:        state.Epoch,
		Fingerprint:  fingerprint,
		RunID:        runID,
		ReusedResult: reused,
		PublishedAt:  time.Now().UTC(),
		Active:       true,
	}
	for index := range state.Releases {
		if state.Releases[index].ScenarioID == scenarioID {
			state.Releases[index].Active = false
		}
	}
	state.Releases = append(state.Releases, release)
	if err := s.writeState(state); err != nil {
		return nil, err
	}
	return &release, nil
}

// ListReleases returns the release history for a scenario.
func (s *Store) ListReleases(scenarioID string) ([]Release, error) {
	state, err := s.readState()
	if err != nil {
		return nil, err
	}
	releases := make([]Release, 0)
	for _, release := range state.Releases {
		if release.ScenarioID == scenarioID {
			releases = append(releases, release)
		}
	}
	return releases, nil
}

// State exposes a snapshot for the report API.
func (s *Store) State() (stateFile, error) {
	return s.readState()
}
