package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"tablemerge/internal/mock"
	"tablemerge/internal/model"
)

func atomicWriteJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s-%d-%s", prefix, time.Now().Unix(), hex.EncodeToString(b))
}

// NewRollbackID returns a unique rollback-point identifier.
func NewRollbackID() string { return newID("rb") }

// LockConfig snapshots schema versions and row identifiers into the config.
func (s *Store) LockConfig(cfg *model.JoinConfig) error {
	leftIDs := mock.AllRowIDs(s.left)
	rightIDs := mock.AllRowIDs(s.right)
	cfg.Lock = &model.Lock{
		LockedAt:     time.Now().UTC(),
		LeftVersion:  s.left.SchemaVer,
		RightVersion: s.right.SchemaVer,
		LeftRowIDs:   leftIDs,
		RightRowIDs:  rightIDs,
		LeftRowHash:  mock.RowSetHash(leftIDs),
		RightRowHash: mock.RowSetHash(rightIDs),
	}
	cfg.UpdatedAt = time.Now().UTC()
	return s.SaveConfig(*cfg)
}

// LoadMerge reads the current merged dataset.
func (s *Store) LoadMerge() (*model.MergeState, error) {
	raw, err := os.ReadFile(s.mergePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var state model.MergeState
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, err
	}
	return &state, nil
}

// CommitMerge verifies the lock, stores a rollback point of the previous
// merged dataset and atomically replaces it with the new one.
func (s *Store) CommitMerge(cfg *model.JoinConfig, cols []string, rows []model.Row) (*model.RollbackPoint, error) {
	if err := s.VerifyLock(cfg); err != nil {
		return nil, err
	}
	previous, err := s.LoadMerge()
	if err != nil {
		return nil, err
	}

	rb := &model.RollbackPoint{
		ID:         NewRollbackID(),
		CreatedAt:  time.Now().UTC(),
		Reason:     "snapshot before merge of " + cfg.LeftName + " and " + cfg.RightName,
		ConfigID:   cfg.ID,
		JoinType:   cfg.JoinType,
		MergedRows: nil,
		OutputCols: nil,
	}
	if previous != nil {
		rb.MergedRows = previous.Rows
		rb.OutputCols = previous.OutputCols
	}

	state := model.MergeState{
		ConfigID:   cfg.ID,
		JoinType:   cfg.JoinType,
		OutputCols: cols,
		Rows:       rows,
		MergedAt:   time.Now().UTC(),
		Rollback:   rb,
	}
	if err := atomicWriteJSON(s.mergePath, state); err != nil {
		return nil, err
	}

	cfg.Lock.Merged = true
	cfg.UpdatedAt = time.Now().UTC()
	if err := s.SaveConfig(*cfg); err != nil {
		return nil, err
	}
	return rb, nil
}

// Rollback restores the snapshot stored at the rollback point. When the
// point holds no rows the merged dataset is removed entirely.
func (s *Store) Rollback() (*model.RollbackPoint, error) {
	state, err := s.LoadMerge()
	if err != nil {
		return nil, err
	}
	if state == nil || state.Rollback == nil {
		return nil, errors.New("no rollback point available")
	}
	rb := state.Rollback
	if rb.Replayed {
		return nil, errors.New("rollback point already consumed; full batch rollback is one-shot")
	}
	if len(rb.MergedRows) == 0 {
		if err := os.Remove(s.mergePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		return rb, nil
	}
	restored := model.MergeState{
		ConfigID:   rb.ConfigID,
		JoinType:   rb.JoinType,
		OutputCols: rb.OutputCols,
		Rows:       rb.MergedRows,
		MergedAt:   time.Now().UTC(),
	}
	consumed := *rb
	consumed.Replayed = true
	restored.Rollback = &consumed
	if err := atomicWriteJSON(s.mergePath, restored); err != nil {
		return nil, err
	}
	return rb, nil
}
