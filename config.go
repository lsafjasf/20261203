package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// 政策引用与复审条件的 JSON 同时保存在 data/ 目录（任务要求）并通过
// go:embed 编入二进制，保证从任意工作目录启动或运行 go test 时都能加载。

//go:embed data/policies.json
var embeddedPolicies []byte

//go:embed data/review_conditions.json
var embeddedConditions []byte

//go:embed data/mock_alternatives.json
var embeddedMockAlternatives []byte

//go:embed static
var embeddedStaticFS embed.FS

// Config 是三份 JSON 配置的内存表示，启动时加载，运行期只读。
type Config struct {
	Policies   PoliciesFile
	Conditions ReviewConditionsFile
	Mock       MockAlternativesFile
}

func loadConfigFile(path string, fallback []byte, target any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		raw = fallback
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

// LoadConfig 从 dataDir 读取政策引用、复审条件与 mock 方案。
func LoadConfig(dataDir string) (*Config, error) {
	cfg := &Config{}
	if err := loadConfigFile(filepath.Join(dataDir, "policies.json"), embeddedPolicies, &cfg.Policies); err != nil {
		return nil, err
	}
	if err := loadConfigFile(filepath.Join(dataDir, "review_conditions.json"), embeddedConditions, &cfg.Conditions); err != nil {
		return nil, err
	}
	if err := loadConfigFile(filepath.Join(dataDir, "mock_alternatives.json"), embeddedMockAlternatives, &cfg.Mock); err != nil {
		return nil, err
	}
	if len(cfg.Policies.Policies) == 0 {
		return nil, fmt.Errorf("policies.json 中没有制度版本")
	}
	return cfg, nil
}
