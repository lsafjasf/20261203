package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store 把所有状态持久化到 data/ 目录下的 JSON 文件。
type Store struct {
	dir       string
	mu        sync.Mutex
	Datasets  map[string]*Dataset         `json:"datasets"`
	Mappings  map[string]*Mapping         `json:"mappings"`
	Snapshots map[string]*VersionSnapshot `json:"snapshots"` // key: datasetID:version
	Assets    map[string]*Asset           `json:"assets"`
	seq       int
}

func NewStore(dir string) (*Store, error) {
	s := &Store{
		dir:       dir,
		Datasets:  map[string]*Dataset{},
		Mappings:  map[string]*Mapping{},
		Snapshots: map[string]*VersionSnapshot{},
		Assets:    map[string]*Asset{},
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

// load 从 JSON 文件恢复状态；文件不存在时视为空状态。
func (s *Store) load() error {
	blob := struct {
		Datasets  map[string]*Dataset         `json:"datasets"`
		Mappings  map[string]*Mapping         `json:"mappings"`
		Snapshots map[string]*VersionSnapshot `json:"snapshots"`
		Assets    map[string]*Asset           `json:"assets"`
		Seq       int                         `json:"seq"`
	}{}
	data, err := os.ReadFile(s.statePath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &blob); err != nil {
		return fmt.Errorf("解析状态文件失败: %w", err)
	}
	if blob.Datasets != nil {
		s.Datasets = blob.Datasets
	}
	if blob.Mappings != nil {
		s.Mappings = blob.Mappings
	}
	if blob.Snapshots != nil {
		s.Snapshots = blob.Snapshots
	}
	if blob.Assets != nil {
		s.Assets = blob.Assets
	}
	s.seq = blob.Seq
	return nil
}

func (s *Store) statePath() string { return filepath.Join(s.dir, "state.json") }

// save 全量落盘（写临时文件后原子替换）。
func (s *Store) save() error {
	blob := map[string]any{
		"datasets":  s.Datasets,
		"mappings":  s.Mappings,
		"snapshots": s.Snapshots,
		"assets":    s.Assets,
		"seq":       s.seq,
	}
	data, err := json.MarshalIndent(blob, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.statePath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.statePath())
}

// nextID 生成短 ID。
func (s *Store) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano()/1e6, s.seq)
}

func snapshotKey(datasetID string, version int) string {
	return fmt.Sprintf("%s:%d", datasetID, version)
}

// snapshotLocked 保存当前字段快照（调用方需持有锁）。
func (s *Store) snapshotLocked(ds *Dataset) {
	fields := make([]Field, len(ds.Fields))
	copy(fields, ds.Fields)
	s.Snapshots[snapshotKey(ds.ID, ds.Version)] = &VersionSnapshot{
		DatasetID: ds.ID,
		Version:   ds.Version,
		Fields:    fields,
		CreatedAt: time.Now(),
	}
}

// affectedAssetsLocked 找出引用了指定字段的资产。
func (s *Store) affectedAssetsLocked(datasetID string, fieldNames ...string) []string {
	want := map[string]bool{}
	for _, n := range fieldNames {
		want[n] = true
	}
	var out []string
	for _, a := range s.Assets {
		if a.DatasetID != datasetID {
			continue
		}
		for _, f := range a.Fields {
			if want[f] {
				out = append(out, a.ID)
				break
			}
		}
	}
	return out
}
