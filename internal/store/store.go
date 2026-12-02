// Package store 用 JSON 文件维护评测样本、版本链、撤回记录与语料。
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"evalset/internal/domain"
)

var ErrNotFound = errors.New("record not found")

// DB 是 JSON 文件持久化的数据集合，所有写操作通过同一把锁串行化。
type DB struct {
	mu          sync.RWMutex
	dir         string
	Samples     []domain.Sample      `json:"samples"`
	Batches     []domain.ImportBatch `json:"batches"`
	Snapshots   []domain.Snapshot    `json:"snapshots"`
	Withdrawals []domain.Withdrawal  `json:"withdrawals"`
	Corpus      []domain.CorpusEntry `json:"corpus"`
	Tags        []string             `json:"tags"`
}

// Open 读取数据目录中的 db.json，不存在时返回空库。
func Open(dir string) (*DB, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	db := &DB{dir: dir}
	path := filepath.Join(dir, "db.json")
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return db, nil
	case err != nil:
		return nil, fmt.Errorf("read db: %w", err)
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, db); err != nil {
			return nil, fmt.Errorf("parse db: %w", err)
		}
	}
	db.dir = dir
	return db, nil
}

// Save 原子写回：先写临时文件再 rename，避免半截 JSON 破坏版本链。
func (db *DB) Save() error {
	db.mu.Lock()
	defer db.mu.Unlock()
	data, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal db: %w", err)
	}
	path := filepath.Join(db.dir, "db.json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write tmp db: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("rename db: %w", err)
	}
	return nil
}

// RLock/RUnlock 让服务层在读取期间持有一致视图。
func (db *DB) RLock()   { db.mu.RLock() }
func (db *DB) RUnlock() { db.mu.RUnlock() }

// FindSample 按去重键查找样本（含已撤回样本，防止撤回后重复导入）。
func (db *DB) FindSample(dedupKey string) (domain.Sample, bool) {
	for _, sample := range db.Samples {
		if sample.DedupKey == dedupKey {
			return sample, true
		}
	}
	return domain.Sample{}, false
}

// SampleByID 按 ID 查找样本。
func (db *DB) SampleByID(id string) (domain.Sample, error) {
	for _, sample := range db.Samples {
		if sample.ID == id {
			return sample, nil
		}
	}
	return domain.Sample{}, ErrNotFound
}

// SnapshotByID 按 ID 查找快照。
func (db *DB) SnapshotByID(id string) (domain.Snapshot, error) {
	for _, snapshot := range db.Snapshots {
		if snapshot.ID == id {
			return snapshot, nil
		}
	}
	return domain.Snapshot{}, ErrNotFound
}

// LatestSnapshot 返回最近一次锁定快照，没有时返回零值与 false。
func (db *DB) LatestSnapshot() (domain.Snapshot, bool) {
	if len(db.Snapshots) == 0 {
		return domain.Snapshot{}, false
	}
	return db.Snapshots[len(db.Snapshots)-1], true
}

// ActiveSamples 返回当前未撤回的样本。
func (db *DB) ActiveSamples() []domain.Sample {
	active := make([]domain.Sample, 0, len(db.Samples))
	for _, sample := range db.Samples {
		if sample.Status == "active" {
			active = append(active, sample)
		}
	}
	return active
}
