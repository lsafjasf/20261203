package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

var ErrConflict = errors.New("registry revision conflict")

// Store 负责 JSON 持久化。进程内用互斥锁串行化，跨进程用 flock，
// 保证并发登记不会互相覆盖；写入采用临时文件 + rename 原子替换。
type Store struct {
	path     string
	lockPath string
	mu       sync.Mutex
}

func NewStore(path string) *Store {
	return &Store{path: path, lockPath: path + ".lock"}
}

func (s *Store) lockFile() (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(s.lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("获取登记锁: %w", err)
	}
	return f, nil
}

func (s *Store) loadLocked() (*Registry, error) {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return newRegistry(), nil
	}
	if err != nil {
		return nil, err
	}
	var reg Registry
	if err := json.Unmarshal(raw, &reg); err != nil {
		return nil, fmt.Errorf("登记文件损坏: %w", err)
	}
	if reg.Callers == nil {
		reg = *ensureMaps(&reg)
	}
	return &reg, nil
}

func ensureMaps(reg *Registry) *Registry {
	if reg.Callers == nil {
		reg.Callers = map[string]*Caller{}
	}
	if reg.Impacts == nil {
		reg.Impacts = map[string]*Impact{}
	}
	if reg.Judgments == nil {
		reg.Judgments = map[string]*Judgment{}
	}
	if reg.ChangeLifecycle == nil {
		reg.ChangeLifecycle = map[string]*LifecycleState{}
	}
	if reg.ChangeIndex == nil {
		reg.ChangeIndex = map[string]ChangeMeta{}
	}
	return reg
}

func (s *Store) saveLocked(reg *Registry) error {
	raw, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// mutate 在独占锁内执行读改写。expectedRevision > 0 时启用 CAS 检查，
// 旧值已被其他写者推进则返回 ErrConflict，调用方应基于旧值重试或放弃；
// 0 或 -1 表示不携带修订号（普通请求路径）。
func (s *Store) mutate(expectedRevision int64, fn func(reg *Registry) error) (*Registry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	lf, err := s.lockFile()
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)
		_ = lf.Close()
	}()

	reg, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	if expectedRevision > 0 && reg.Revision != expectedRevision {
		return reg, fmt.Errorf("%w: 期望修订号 %d，当前 %d", ErrConflict, expectedRevision, reg.Revision)
	}
	if err := fn(reg); err != nil {
		return reg, err
	}
	reg.Revision++
	if err := s.saveLocked(reg); err != nil {
		return nil, err
	}
	return reg, nil
}

// Load 返回登记快照，供只读 API 使用。
func (s *Store) Load() (*Registry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lf, err := s.lockFile()
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)
		_ = lf.Close()
	}()
	return s.loadLocked()
}
