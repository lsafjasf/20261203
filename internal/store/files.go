// Package store 负责把领域状态留存到本地 JSON 文件。
// 它是无状态的文件网关：调用方（engine.Service）持有内存状态与锁，
// 每次变更后全量原子写回对应文件（临时文件 + rename）。
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"campaignboard/internal/domain"
)

const (
	CampaignsFile     = "campaigns.json"     // 活动与任务（含锁定标记、计划日期、延期偏移）
	LockRecordsFile   = "locks.json"         // 锁定 / 解锁台账
	CompensationsFile = "compensations.json" // 补偿点与补偿动作台账
)

// Files 指向数据目录中的三个 JSON 文件。
type Files struct {
	Dir string
}

// Open 确保数据目录存在。
func Open(dir string) (*Files, error) {
	if dir == "" {
		dir = "data"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录 %s: %w", dir, err)
	}
	return &Files{Dir: dir}, nil
}

func (f *Files) path(name string) string { return filepath.Join(f.Dir, name) }

// LoadCampaigns 读取 campaigns.json；文件不存在时返回空切片。
func (f *Files) LoadCampaigns() ([]*domain.Campaign, error) {
	var out []*domain.Campaign
	if err := readJSON(f.path(CampaignsFile), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []*domain.Campaign{}
	}
	return out, nil
}

// LoadLocks 读取 locks.json。
func (f *Files) LoadLocks() ([]domain.LockRecord, error) {
	var out []domain.LockRecord
	if err := readJSON(f.path(LockRecordsFile), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []domain.LockRecord{}
	}
	return out, nil
}

// LoadCompensations 读取 compensations.json。
func (f *Files) LoadCompensations() ([]domain.CompensationPoint, error) {
	var out []domain.CompensationPoint
	if err := readJSON(f.path(CompensationsFile), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []domain.CompensationPoint{}
	}
	return out, nil
}

// WriteCampaigns 原子写入活动快照。
func (f *Files) WriteCampaigns(campaigns []*domain.Campaign) error {
	return writeJSONAtomic(f.path(CampaignsFile), campaigns)
}

// WriteLocks 原子写入锁定台账。
func (f *Files) WriteLocks(records []domain.LockRecord) error {
	return writeJSONAtomic(f.path(LockRecordsFile), records)
}

// WriteCompensations 原子写入补偿点台账。
func (f *Files) WriteCompensations(points []domain.CompensationPoint) error {
	return writeJSONAtomic(f.path(CompensationsFile), points)
}

func readJSON(path string, dst any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取 %s: %w", path, err)
	}
	if len(trimSpace(b)) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return fmt.Errorf("解析 %s: %w", path, err)
	}
	return nil
}

func trimSpace(b []byte) []byte {
	for len(b) > 0 {
		switch b[0] {
		case ' ', '\n', '\r', '\t':
			b = b[1:]
		default:
			return b
		}
	}
	return b
}

func writeJSONAtomic(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 %s: %w", path, err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return fmt.Errorf("写入临时文件 %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("原子替换 %s: %w", path, err)
	}
	return nil
}
