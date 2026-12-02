package runbook

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// CheckDef 本地 mock 中定义的检查步骤模板。
type CheckDef struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Command string `json:"command"`
	Expect  string `json:"expect"`
}

// IncidentHint 本地 mock 中定义的事故提示。
type IncidentHint struct {
	ID       string   `json:"id"`
	Severity string   `json:"severity"`
	Summary  string   `json:"summary"`
	Advice   []string `json:"advice"`
}

// Mock 从本地 JSON 文件读取检查步骤与事故提示。
type Mock struct {
	dir string
}

func NewMock(dir string) *Mock { return &Mock{dir: dir} }

func (m *Mock) Checks() (map[string]CheckDef, error) {
	var defs []CheckDef
	if err := m.load("checks.json", &defs); err != nil {
		return nil, err
	}
	out := make(map[string]CheckDef, len(defs))
	for _, d := range defs {
		out[d.ID] = d
	}
	return out, nil
}

func (m *Mock) Incidents() ([]IncidentHint, error) {
	var hints []IncidentHint
	if err := m.load("incidents.json", &hints); err != nil {
		return nil, err
	}
	return hints, nil
}

// AllowedPermissions 本地 mock 定义的可用命令权限集合。
func (m *Mock) AllowedPermissions() (map[string]bool, error) {
	var cfg struct {
		Permissions []string `json:"permissions"`
	}
	if err := m.load("permissions.json", &cfg); err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(cfg.Permissions))
	for _, p := range cfg.Permissions {
		out[p] = true
	}
	return out, nil
}

func (m *Mock) load(name string, v any) error {
	raw, err := os.ReadFile(filepath.Join(m.dir, name))
	if err != nil {
		return fmt.Errorf("读取 mock %s 失败: %w", name, err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("解析 mock %s 失败: %w", name, err)
	}
	return nil
}
