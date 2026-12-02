// Package store 把所有服务状态持久化到本地 JSON 文件，
// 不依赖任何外部数据库或第三方库。
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

var ErrNotFound = errors.New("record not found")

// Store 基于 JSON 文件的存储。
// fileMu 保证文件读写的一致性；contractLocks 保证同一合同的并发分派串行化。
type Store struct {
	dir string

	fileMu sync.RWMutex

	lockMu        sync.Mutex
	contractLocks map[string]*sync.Mutex
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return &Store{dir: dir, contractLocks: make(map[string]*sync.Mutex)}, nil
}

// LockContract 返回某合同的专用锁，分派与改派在该锁内完成。
func (s *Store) LockContract(contractID string) func() {
	s.lockMu.Lock()
	mu, ok := s.contractLocks[contractID]
	if !ok {
		mu = &sync.Mutex{}
		s.contractLocks[contractID] = mu
	}
	s.lockMu.Unlock()

	mu.Lock()
	return mu.Unlock
}

// LockAllContracts 按 ID 排序后依次锁定全部合同，
// 供容量变化触发的全局重算使用，避免死锁。
func (s *Store) LockAllContracts(ids []string) func() {
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	unlocks := make([]func(), 0, len(sorted))
	for _, id := range sorted {
		unlocks = append(unlocks, s.LockContract(id))
	}
	return func() {
		for i := len(unlocks) - 1; i >= 0; i-- {
			unlocks[i]()
		}
	}
}

func (s *Store) path(name string) string {
	return filepath.Join(s.dir, name+".json")
}

// readJSON 读取一个聚合文件；文件不存在时返回空切片。
func readJSON[T any](s *Store, name string) ([]T, error) {
	s.fileMu.RLock()
	defer s.fileMu.RUnlock()

	data, err := os.ReadFile(s.path(name))
	if errors.Is(err, os.ErrNotExist) {
		return []T{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if len(data) == 0 {
		return []T{}, nil
	}
	var items []T
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, fmt.Errorf("decode %s: %w", name, err)
	}
	return items, nil
}

// writeJSON 以临时文件 + 原子替换的方式写入聚合文件。
func writeJSON[T any](s *Store, name string, items []T) error {
	s.fileMu.Lock()
	defer s.fileMu.Unlock()

	if items == nil {
		items = []T{}
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}
	tmp := s.path(name) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := os.Rename(tmp, s.path(name)); err != nil {
		return fmt.Errorf("commit %s: %w", name, err)
	}
	return nil
}
