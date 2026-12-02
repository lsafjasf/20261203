package runbook

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Store 负责 runbook、服务版本与阻断状态的 JSON 持久化。
type Store struct {
	dir string
}

func NewStore(dir string) *Store { return &Store{dir: dir} }

func (s *Store) LoadRunbook() (*Runbook, error) {
	var rb Runbook
	if err := s.load("runbook.json", &rb); err != nil {
		return nil, err
	}
	return &rb, nil
}

func (s *Store) LoadService() (*ServiceState, error) {
	var svc ServiceState
	if err := s.load("service.json", &svc); err != nil {
		return nil, err
	}
	return &svc, nil
}

func (s *Store) SaveService(svc *ServiceState) error {
	return s.save("service.json", svc)
}

// LoadBlockState 读取阻断状态；文件不存在时返回空状态。
func (s *Store) LoadBlockState() (*BlockState, error) {
	var st BlockState
	err := s.load(filepath.Join("state", "blocks.json"), &st)
	if errors.Is(err, fs.ErrNotExist) {
		return &BlockState{}, nil
	}
	if err != nil {
		return nil, err
	}
	return &st, nil
}

func (s *Store) SaveBlockState(st *BlockState) error {
	return s.save(filepath.Join("state", "blocks.json"), st)
}

func (s *Store) load(name string, v any) error {
	raw, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("解析 %s 失败: %w", name, err)
	}
	return nil
}

func (s *Store) save(name string, v any) error {
	full := filepath.Join(s.dir, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := full + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, full)
}
