package store

import (
	"fmt"
	"os"
	"path/filepath"

	"branchd/internal/domain"
)

// Store aggregates every JSON file that the branch service persists.
type Store struct {
	Dir string

	Sessions   *Collection[domain.Session]
	Branches   *Collection[domain.Branch]
	Snapshots  *Collection[domain.ContextSnapshot]
	Messages   *Collection[domain.Message]
	Retrievals *Collection[domain.RetrievalResult]
	Candidates *Collection[domain.AnswerCandidate]
	ToolCalls  *Collection[domain.ToolCall]
	Merges     *Collection[domain.MergeEdge]
	Conflicts  *Collection[domain.MergeConflict]
}

// Open loads (or initializes) all JSON files under dataDir.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	sessions, err := LoadCollection[domain.Session](dataDir, "sessions.json")
	if err != nil {
		return nil, err
	}
	branches, err := LoadCollection[domain.Branch](dataDir, "branches.json")
	if err != nil {
		return nil, err
	}
	snapshots, err := LoadCollection[domain.ContextSnapshot](dataDir, "snapshots.json")
	if err != nil {
		return nil, err
	}
	messages, err := LoadCollection[domain.Message](dataDir, "messages.json")
	if err != nil {
		return nil, err
	}
	retrievals, err := LoadCollection[domain.RetrievalResult](dataDir, "retrievals.json")
	if err != nil {
		return nil, err
	}
	candidates, err := LoadCollection[domain.AnswerCandidate](dataDir, "candidates.json")
	if err != nil {
		return nil, err
	}
	toolCalls, err := LoadCollection[domain.ToolCall](dataDir, "tool_calls.json")
	if err != nil {
		return nil, err
	}
	merges, err := LoadCollection[domain.MergeEdge](dataDir, "merges.json")
	if err != nil {
		return nil, err
	}
	conflicts, err := LoadCollection[domain.MergeConflict](dataDir, "conflicts.json")
	if err != nil {
		return nil, err
	}

	return &Store{
		Dir:        dataDir,
		Sessions:   sessions,
		Branches:   branches,
		Snapshots:  snapshots,
		Messages:   messages,
		Retrievals: retrievals,
		Candidates: candidates,
		ToolCalls:  toolCalls,
		Merges:     merges,
		Conflicts:  conflicts,
	}, nil
}

// Path returns the absolute path of one backing JSON file.
func (s *Store) Path(name string) string {
	return filepath.Join(s.Dir, name)
}
