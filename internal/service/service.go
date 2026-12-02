package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"example.com/codexplain/internal/analyzer"
	"example.com/codexplain/internal/domain"
	"example.com/codexplain/internal/generator"
	"example.com/codexplain/internal/store"
)

type Service struct {
	mu        sync.Mutex
	root      string
	store     *store.Store
	state     *domain.State
	generator *generator.Mock
}

type RebuildResult struct {
	SnapshotID string                       `json:"snapshotId"`
	Revision   int                          `json:"revision"`
	Files      []analyzer.FileVersionChange `json:"files"`
	Affected   []domain.ImpactReason        `json:"affected"`
	Unchanged  int                          `json:"unchanged"`
	Added      int                          `json:"added"`
	Removed    int                          `json:"removed"`
}

type Dashboard struct {
	Workspace           string                `json:"workspace"`
	StatePath           string                `json:"statePath"`
	SchemaVersion       int                   `json:"schemaVersion"`
	Generation          int64                 `json:"generation"`
	Snapshot            *domain.Snapshot      `json:"snapshot"`
	Symbols             []domain.SymbolView   `json:"symbols"`
	Affected            []domain.ImpactReason `json:"affected"`
	Stats               Stats                 `json:"stats"`
	Events              []domain.Event        `json:"events"`
	DependencyOverrides map[string]string     `json:"dependencyOverrides"`
}

type Stats struct {
	Symbols      int `json:"symbols"`
	Fresh        int `json:"fresh"`
	Stale        int `json:"stale"`
	Invalidated  int `json:"invalidated"`
	Missing      int `json:"missing"`
	Cached       int `json:"cached"`
	ManualNotes  int `json:"manualNotes"`
	Files        int `json:"files"`
	Dependencies int `json:"dependencies"`
}

func Open(root, statePath string) (*Service, error) {
	if root == "" {
		return nil, errors.New("workspace root is required")
	}
	if statePath == "" {
		return nil, errors.New("state path is required")
	}
	service := &Service{
		root: root, store: store.New(statePath), generator: generator.NewMock(),
	}
	state, err := service.store.Load(root)
	if err != nil {
		return nil, err
	}
	service.state = state
	if _, err := service.reindexLocked("启动时索引"); err != nil {
		return nil, err
	}
	return service, nil
}

func (s *Service) StatePath() string {
	return s.store.Path()
}

func (s *Service) Reindex() (*RebuildResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reindexLocked("手动重索引")
}

func (s *Service) reindexLocked(reason string) (*RebuildResult, error) {
	result, err := analyzer.Scan(s.root, analyzer.Options{
		Previous: s.state.Snapshot, Overrides: s.state.Overrides,
	})
	if err != nil {
		return nil, err
	}
	impact := s.applySnapshot(result.Snapshot)
	s.state.Generation++
	s.appendEvent("reindex", reason, map[string]string{
		"snapshot": result.Snapshot.ID,
		"affected": fmt.Sprintf("%d", len(impact.Affected)),
	})
	if err := s.store.Save(s.state); err != nil {
		return nil, err
	}
	return &RebuildResult{
		SnapshotID: result.Snapshot.ID, Revision: result.Snapshot.Revision,
		Files: fileChanges(result.Files), Affected: impact.Affected,
		Unchanged: impact.Unchanged, Added: impact.Added, Removed: impact.Removed,
	}, nil
}

func fileChanges(changes map[string]analyzer.FileVersionChange) []analyzer.FileVersionChange {
	var result []analyzer.FileVersionChange
	for _, change := range changes {
		if change.Added || change.Removed || change.Changed {
			result = append(result, change)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result
}

func (s *Service) appendEvent(kind, message string, data map[string]string) {
	s.state.Events = append(s.state.Events, domain.Event{
		At: time.Now().UTC(), Type: kind, Message: message, Data: data,
	})
	if len(s.state.Events) > 80 {
		s.state.Events = s.state.Events[len(s.state.Events)-80:]
	}
}

func fingerprint(parts ...string) string {
	data, _ := json.Marshal(parts)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func cloneState(state *domain.State) *domain.State {
	data, _ := json.Marshal(state)
	var copied domain.State
	_ = json.Unmarshal(data, &copied)
	return &copied
}

func normalizeVersion(version string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		return ""
	}
	if !strings.HasPrefix(version, "v") && !strings.Contains(version, "-") {
		return "v" + version
	}
	return version
}
