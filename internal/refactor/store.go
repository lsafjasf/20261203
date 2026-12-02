package refactor

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const (
	plansFile         = "plans.json"
	snapshotsFile     = "dependency-snapshots.json"
	verificationsFile = "verification-tasks.json"
	rollbacksFile     = "rollback-points.json"
	idempotencyFile   = "idempotency.json"
	eventsFile        = "execution-events.json"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	mu            sync.RWMutex
	dir           string
	plans         []*Plan
	snapshots     []*DependencySnapshot
	verifications []*VerificationTask
	rollbacks     []*RollbackPoint
	idempotency   map[string]*IdempotencyRecord
	events        []*Event
}

func NewStore(dir string) (*Store, error) {
	s := &Store{dir: dir, idempotency: make(map[string]*IdempotencyRecord)}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	for _, item := range []struct {
		name string
		dest any
	}{
		{plansFile, &s.plans},
		{snapshotsFile, &s.snapshots},
		{verificationsFile, &s.verifications},
		{rollbacksFile, &s.rollbacks},
		{idempotencyFile, &s.idempotency},
		{eventsFile, &s.events},
	} {
		if err := s.load(item.name, item.dest); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) load(name string, dest any) error {
	raw, err := os.ReadFile(filepath.Join(s.dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("decode %s: %w", name, err)
	}
	return nil
}

func (s *Store) writeLocked(name string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}
	raw = append(raw, '\n')
	path := filepath.Join(s.dir, name)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace %s: %w", name, err)
	}
	return nil
}

func clone[T any](value T) T {
	raw, _ := json.Marshal(value)
	var out T
	_ = json.Unmarshal(raw, &out)
	return out
}

func (s *Store) SavePlan(plan Plan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	plan.UpdatedAt = time.Now().UTC()
	for i, existing := range s.plans {
		if existing.ID == plan.ID {
			s.plans[i] = clone(&plan)
			return s.writeLocked(plansFile, s.plans)
		}
	}
	s.plans = append(s.plans, clone(&plan))
	return s.writeLocked(plansFile, s.plans)
}

func (s *Store) GetPlan(id string) (Plan, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, plan := range s.plans {
		if plan.ID == id {
			return clone(*plan), nil
		}
	}
	return Plan{}, ErrNotFound
}

func (s *Store) ListPlans() []Plan {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Plan, 0, len(s.plans))
	for _, plan := range s.plans {
		out = append(out, clone(*plan))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Store) AddSnapshot(snapshot DependencySnapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshots = append(s.snapshots, clone(&snapshot))
	return s.writeLocked(snapshotsFile, s.snapshots)
}

func (s *Store) Snapshots(planID string) []DependencySnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []DependencySnapshot{}
	for _, item := range s.snapshots {
		if item.PlanID == planID {
			out = append(out, clone(*item))
		}
	}
	return out
}

func (s *Store) AddVerification(task VerificationTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.verifications = append(s.verifications, clone(&task))
	return s.writeLocked(verificationsFile, s.verifications)
}

func (s *Store) UpdateVerification(id, status, output string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, task := range s.verifications {
		if task.ID != id {
			continue
		}
		task.Status = status
		task.Output = output
		if status == "passed" || status == "failed" || status == "rolled_back" {
			now := time.Now().UTC()
			task.CompletedAt = &now
		}
		return s.writeLocked(verificationsFile, s.verifications)
	}
	return ErrNotFound
}

func (s *Store) Verifications(planID string) []VerificationTask {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []VerificationTask{}
	for _, item := range s.verifications {
		if item.PlanID == planID {
			out = append(out, clone(*item))
		}
	}
	return out
}

func (s *Store) AddRollback(point RollbackPoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rollbacks = append(s.rollbacks, clone(&point))
	return s.writeLocked(rollbacksFile, s.rollbacks)
}

func (s *Store) UpdateRollback(id, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, point := range s.rollbacks {
		if point.ID == id {
			point.Status = status
			now := time.Now().UTC()
			point.RestoredAt = &now
			return s.writeLocked(rollbacksFile, s.rollbacks)
		}
	}
	return ErrNotFound
}

func (s *Store) Rollbacks(planID string) []RollbackPoint {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []RollbackPoint{}
	for _, item := range s.rollbacks {
		if item.PlanID == planID {
			out = append(out, clone(*item))
		}
	}
	return out
}

func (s *Store) GetIdempotency(key string) (IdempotencyRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.idempotency[key]
	if !ok {
		return IdempotencyRecord{}, false
	}
	return clone(*item), true
}

func (s *Store) SaveIdempotency(record IdempotencyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idempotency[record.Key] = clone(&record)
	return s.writeLocked(idempotencyFile, s.idempotency)
}

func (s *Store) IdempotencyRecords(planID string) []IdempotencyRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []IdempotencyRecord{}
	for _, record := range s.idempotency {
		if record.PlanID == planID {
			out = append(out, clone(*record))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (s *Store) AddEvent(event Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, clone(&event))
	if len(s.events) > 500 {
		s.events = s.events[len(s.events)-500:]
	}
	return s.writeLocked(eventsFile, s.events)
}

func (s *Store) Events(planID string) []Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []Event{}
	for _, event := range s.events {
		if event.PlanID == planID {
			out = append(out, clone(*event))
		}
	}
	return out
}

func hashValue(value any) string {
	raw, _ := json.Marshal(value)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}
