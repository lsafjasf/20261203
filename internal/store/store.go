package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/lsafjasf/auditserver/internal/domain"
)

var ErrNotFound = errors.New("record not found")

// Store 负责把全部状态持久化到本地 JSON 文件。
// 写操作通过互斥锁串行化，并以临时文件 + rename 实现原子落盘。
type Store struct {
	mu   sync.Mutex
	path string
	data domain.State
}

func New(dir string) *Store {
	return &Store{path: filepath.Join(dir, "audit-state.json")}
}

// Load 从 JSON 文件加载；文件不存在时返回空状态。
func (s *Store) Load() (domain.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.data = domain.State{Materials: map[string]domain.Material{}}
			return s.clone(), nil
		}
		return domain.State{}, err
	}
	var st domain.State
	if err := json.Unmarshal(raw, &st); err != nil {
		return domain.State{}, fmt.Errorf("parse %s: %w", s.path, err)
	}
	if st.Materials == nil {
		st.Materials = map[string]domain.Material{}
	}
	s.data = st
	return s.clone(), nil
}

// Save 原子写入完整状态。
func (s *Store) Save(st domain.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	s.data = st
	return nil
}

// clone 返回深拷贝，避免调用方绕过锁修改内部数据。
func (s *Store) clone() domain.State {
	raw, _ := json.Marshal(s.data)
	var out domain.State
	_ = json.Unmarshal(raw, &out)
	if out.Materials == nil {
		out.Materials = map[string]domain.Material{}
	}
	return out
}
