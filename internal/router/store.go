package router

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Store struct {
	mu        sync.RWMutex
	dir       string
	policy    PolicyFile
	decisions []Decision
}

func NewStore(dir string) (*Store, error) {
	if dir == "" {
		dir = "data"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	store := &Store{dir: dir}
	if err := store.loadPolicies(); err != nil {
		return nil, err
	}
	if err := store.loadHistory(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) loadPolicies() error {
	path := filepath.Join(s.dir, "policies.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.policy = PolicyFile{ActiveVersion: "v2", Versions: DefaultPolicies}
		return s.persistPoliciesLocked()
	}
	if err != nil {
		return fmt.Errorf("read policies: %w", err)
	}
	if err := json.Unmarshal(data, &s.policy); err != nil {
		return fmt.Errorf("decode policies: %w", err)
	}
	if len(s.policy.Versions) == 0 {
		s.policy = PolicyFile{ActiveVersion: "v2", Versions: DefaultPolicies}
		return s.persistPoliciesLocked()
	}
	valid := false
	for _, policy := range s.policy.Versions {
		if policy.ID == s.policy.ActiveVersion {
			valid = true
			break
		}
	}
	if !valid {
		s.policy.ActiveVersion = s.policy.Versions[0].ID
		return s.persistPoliciesLocked()
	}
	return nil
}

func (s *Store) loadHistory() error {
	path := filepath.Join(s.dir, "history.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.decisions = []Decision{}
		return s.persistHistoryLocked()
	}
	if err != nil {
		return fmt.Errorf("read history: %w", err)
	}
	var file HistoryFile
	if err := json.Unmarshal(data, &file); err != nil {
		return fmt.Errorf("decode history: %w", err)
	}
	s.decisions = file.Decisions
	if s.decisions == nil {
		s.decisions = []Decision{}
	}
	return nil
}

func (s *Store) ActivePolicy() Policy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, policy := range s.policy.Versions {
		if policy.ID == s.policy.ActiveVersion {
			return policy
		}
	}
	return s.policy.Versions[0]
}

func (s *Store) Policies() PolicyFile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.policy
}

func (s *Store) SetActivePolicy(id string) (PolicyFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, policy := range s.policy.Versions {
		if policy.ID == id {
			found = true
			break
		}
	}
	if !found {
		return PolicyFile{}, fmt.Errorf("unknown policy version %q", id)
	}
	s.policy.ActiveVersion = id
	if err := s.persistPoliciesLocked(); err != nil {
		return PolicyFile{}, err
	}
	return s.policy, nil
}

func (s *Store) AppendDecision(decision Decision) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.decisions = append(s.decisions, decision)
	if err := s.persistHistoryLocked(); err != nil {
		s.decisions = s.decisions[:len(s.decisions)-1]
		return err
	}
	return nil
}

func (s *Store) Decisions() []Decision {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Decision, len(s.decisions))
	copy(result, s.decisions)
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result
}

type DecisionFilter struct {
	Query   string
	Version string
	Task    string
	Limit   int
}

func (s *Store) SearchDecisions(filter DecisionFilter) []Decision {
	s.mu.RLock()
	defer s.mu.RUnlock()
	query := strings.ToLower(strings.TrimSpace(filter.Query))
	result := make([]Decision, 0, len(s.decisions))
	for _, decision := range s.decisions {
		if filter.Version != "" && decision.PolicyVersion != filter.Version {
			continue
		}
		if filter.Task != "" && decision.Request.TaskType != filter.Task {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(decisionSearchText(decision)), query) {
			continue
		}
		result = append(result, decision)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	if filter.Limit > 0 && len(result) > filter.Limit {
		result = result[:filter.Limit]
	}
	return result
}

func decisionSearchText(decision Decision) string {
	var b strings.Builder
	b.WriteString(decision.ID)
	b.WriteByte(' ')
	b.WriteString(decision.PolicyVersion)
	b.WriteByte(' ')
	b.WriteString(decision.PolicyName)
	b.WriteByte(' ')
	b.WriteString(decision.Request.TaskType)
	b.WriteByte(' ')
	b.WriteString(decision.Primary)
	b.WriteByte(' ')
	b.WriteString(decision.PrimaryName)
	b.WriteByte(' ')
	b.WriteString(strings.Join(decision.FallbackChain, " "))
	for _, attempt := range decision.Attempts {
		b.WriteByte(' ')
		b.WriteString(attempt.ModelName)
		b.WriteByte(' ')
		b.WriteString(attempt.Response)
	}
	return b.String()
}

func (s *Store) Decision(id string) (Decision, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, decision := range s.decisions {
		if decision.ID == id {
			return decision, true
		}
	}
	return Decision{}, false
}

func (s *Store) persistPoliciesLocked() error {
	return writeJSONAtomic(filepath.Join(s.dir, "policies.json"), s.policy)
}

func (s *Store) persistHistoryLocked() error {
	file := HistoryFile{UpdatedAt: time.Now().UTC(), Decisions: s.decisions}
	return writeJSONAtomic(filepath.Join(s.dir, "history.json"), file)
}

func writeJSONAtomic(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".json-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
