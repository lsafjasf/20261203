package mock

import (
	"embed"
	"encoding/json"
	"fmt"
)

//go:embed *.json
var mockFS embed.FS

type Field struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
	Note     string `json:"note"`
}

type Method struct {
	Name     string  `json:"name"`
	HTTPPath string  `json:"httpPath"`
	Request  []Field `json:"request"`
	Response []Field `json:"response"`
}

type Interface struct {
	Service        string   `json:"service"`
	Version        string   `json:"version"`
	ReleasedAt     string   `json:"releasedAt"`
	Status         string   `json:"status"`
	MigrationSteps []string `json:"migrationSteps"`
	Methods        []Method `json:"methods"`
}

// Load 读取并按版本号排序全部本地 mock 接口定义。
func Load() ([]Interface, error) {
	entries := []string{"v1.json", "v2.json", "v3.json"}
	out := make([]Interface, 0, len(entries))
	for _, name := range entries {
		raw, err := mockFS.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("读取 %s: %w", name, err)
		}
		var it Interface
		if err := json.Unmarshal(raw, &it); err != nil {
			return nil, fmt.Errorf("解析 %s: %w", name, err)
		}
		out = append(out, it)
	}
	return out, nil
}

// Find 按版本号定位接口定义。
func Find(all []Interface, version string) (Interface, bool) {
	for _, it := range all {
		if it.Version == version {
			return it, true
		}
	}
	return Interface{}, false
}
