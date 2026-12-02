package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// Store 将所有状态持久化到 data/ 下的 JSON 文件：
// snapshots.json（查询快照）、reviews.json（评审与当前风险）、
// risks_archive.json（旧风险）、confirmations.json（人工确认项）。
type Store struct {
	mu   sync.Mutex
	dir  string
	data storeData
}

type storeData struct {
	Snapshots     []QuerySnapshot `json:"snapshots"`
	Reviews       []Review        `json:"reviews"`
	RisksArchive  []Risk          `json:"risksArchive"`
	Confirmations []Confirmation  `json:"confirmations"`
	Schema        SchemaState     `json:"schema"`
	NextID        int64           `json:"nextId"`
}

func OpenStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	if s.data.Schema.SchemaVersion == nil {
		// 初始 mock 元数据：三张表，版本均从 1 开始。
		s.data.Schema = SchemaState{
			SchemaVersion: map[string]int{"orders": 1, "users": 1, "items": 1},
			IndexVersion:  map[string]int{"orders": 1, "users": 1, "items": 1},
		}
	}
	if s.data.NextID == 0 {
		s.data.NextID = 1
	}
	return s, s.saveLocked()
}

func (s *Store) load() error {
	files := map[string]any{
		"snapshots.json":     &s.data.Snapshots,
		"reviews.json":       &s.data.Reviews,
		"risks_archive.json": &s.data.RisksArchive,
		"confirmations.json": &s.data.Confirmations,
		"schema.json":        &s.data.Schema,
	}
	for name, dst := range files {
		raw, err := os.ReadFile(filepath.Join(s.dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			return fmt.Errorf("parse %s: %w", name, err)
		}
	}
	var meta struct {
		NextID int64 `json:"nextId"`
	}
	if raw, err := os.ReadFile(filepath.Join(s.dir, "meta.json")); err == nil {
		if err := json.Unmarshal(raw, &meta); err != nil {
			return fmt.Errorf("parse meta.json: %w", err)
		}
		s.data.NextID = meta.NextID
	}
	return nil
}

// saveLocked 全量落盘，调用方必须已持有锁。写临时文件后 rename 保证原子性。
func (s *Store) saveLocked() error {
	files := map[string]any{
		"snapshots.json":     s.data.Snapshots,
		"reviews.json":       s.data.Reviews,
		"risks_archive.json": s.data.RisksArchive,
		"confirmations.json": s.data.Confirmations,
		"schema.json":        s.data.Schema,
		"meta.json":          map[string]int64{"nextId": s.data.NextID},
	}
	for name, v := range files {
		raw, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		tmp := filepath.Join(s.dir, name+".tmp")
		if err := os.WriteFile(tmp, raw, 0o644); err != nil {
			return err
		}
		if err := os.Rename(tmp, filepath.Join(s.dir, name)); err != nil {
			return err
		}
	}
	return nil
}

// genIDLocked 生成单调递增 ID，调用方必须已持有锁。
func (s *Store) genIDLocked(prefix string) string {
	id := fmt.Sprintf("%s-%06d", prefix, s.data.NextID)
	s.data.NextID++
	return id
}
