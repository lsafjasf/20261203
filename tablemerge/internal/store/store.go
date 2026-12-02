// Package store persists join configs, field mappings, merged snapshots
// and rollback points as JSON files with atomic writes.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"tablemerge/internal/mock"
	"tablemerge/internal/model"
)

var (
	ErrNotFound      = errors.New("join config not found")
	ErrLockMissing   = errors.New("table structure is not locked; lock before merging")
	ErrSchemaChanged = errors.New("locked table structure or row identity set has changed")
)

// Store keeps mock tables in memory and JSON artifacts on disk.
type Store struct {
	dir        string
	left       *model.Table
	right      *model.Table
	configPath string
	mergePath  string
}

func New(dir string) *Store {
	left, right := mock.LoadTables()
	return &Store{
		dir: dir, left: left, right: right,
		configPath: filepath.Join(dir, "join_configs.json"),
		mergePath:  filepath.Join(dir, "merged_data.json"),
	}
}

func (s *Store) Left() *model.Table  { return s.left }
func (s *Store) Right() *model.Table { return s.right }

func (s *Store) Table(name string) (*model.Table, bool) {
	switch name {
	case s.left.Name:
		return s.left, true
	case s.right.Name:
		return s.right, true
	default:
		return nil, false
	}
}

// DriftSchema bumps the schema version of a table (demo helper) and
// appends a marker row so the row-identity hash also changes.
func (s *Store) DriftSchema(name string) (*model.Table, bool) {
	t, ok := s.Table(name)
	if !ok {
		return nil, false
	}
	t.SchemaVer = t.SchemaVer + "-drifted"
	t.Rows = append(t.Rows, model.Row{"__drift_marker__": "structure changed"})
	return t, true
}

// LoadConfigs reads every persisted join config.
func (s *Store) LoadConfigs() ([]model.JoinConfig, error) {
	raw, err := os.ReadFile(s.configPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var configs []model.JoinConfig
	if len(raw) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(raw, &configs); err != nil {
		return nil, err
	}
	return configs, nil
}

func (s *Store) findConfig(id string) (*model.JoinConfig, error) {
	configs, err := s.LoadConfigs()
	if err != nil {
		return nil, err
	}
	for i := range configs {
		if configs[i].ID == id {
			return &configs[i], nil
		}
	}
	return nil, ErrNotFound
}

// GetConfig returns one config by id.
func (s *Store) GetConfig(id string) (*model.JoinConfig, error) {
	return s.findConfig(id)
}

func (s *Store) saveConfigs(configs []model.JoinConfig) error {
	return atomicWriteJSON(s.configPath, configs)
}

// SaveConfig upserts a config.
func (s *Store) SaveConfig(cfg model.JoinConfig) error {
	configs, err := s.LoadConfigs()
	if err != nil {
		return err
	}
	replaced := false
	for i := range configs {
		if configs[i].ID == cfg.ID {
			configs[i] = cfg
			replaced = true
			break
		}
	}
	if !replaced {
		configs = append(configs, cfg)
	}
	return s.saveConfigs(configs)
}

// VerifyLock checks that locked schema versions and row identity sets
// still match the live mock tables.
func (s *Store) VerifyLock(cfg *model.JoinConfig) error {
	if cfg.Lock == nil {
		return ErrLockMissing
	}
	lock := cfg.Lock
	if lock.LeftVersion != s.left.SchemaVer || lock.RightVersion != s.right.SchemaVer {
		return ErrSchemaChanged
	}
	leftIDs := mock.AllRowIDs(s.left)
	rightIDs := mock.AllRowIDs(s.right)
	if mock.RowSetHash(leftIDs) != lock.LeftRowHash ||
		mock.RowSetHash(rightIDs) != lock.RightRowHash ||
		!slices.Equal(leftIDs, lock.LeftRowIDs) ||
		!slices.Equal(rightIDs, lock.RightRowIDs) {
		return ErrSchemaChanged
	}
	return nil
}
