package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"metricqa/internal/domain"
)

// Store 同时持有实时指标目录、锁定快照和落盘的历史问答结果。
type Store struct {
	mu              sync.RWMutex
	users           map[string]*domain.User
	metrics         map[string]map[string]*domain.Metric // tenantID -> metricID
	snapshots       map[string]*domain.Snapshot
	catalogRevision map[string]int
	historyDir      string
}

func New(historyDir string, seed SeedData) *Store {
	s := &Store{
		users:           map[string]*domain.User{},
		metrics:         map[string]map[string]*domain.Metric{},
		snapshots:       map[string]*domain.Snapshot{},
		catalogRevision: map[string]int{},
		historyDir:      historyDir,
	}
	seed.apply(s)
	return s
}

func (s *Store) Authenticate(token string) (*domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, ok := s.users[token]
	if !ok {
		return nil, fmt.Errorf("无效或缺失的令牌")
	}
	return cloneUser(user), nil
}

func (s *Store) ListMetrics(user *domain.User) []*domain.Metric {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*domain.Metric, 0, len(s.metrics[user.TenantID]))
	for _, m := range s.metrics[user.TenantID] {
		out = append(out, cloneMetric(m))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Snapshot 按租户 + 权限返回（必要时创建）同一锁定快照，追问必须复用它。
func (s *Store) Snapshot(user *domain.User) (*domain.Snapshot, error) {
	permHash := domain.PermissionHash(user.Permissions)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, snap := range s.snapshots {
		// 只复用仍与实时目录一致的快照；目录变更后必须生成新锁定快照。
		if snap.TenantID == user.TenantID && snap.PermissionHash == permHash &&
			s.catalogRevision[user.TenantID] == snap.CatalogRevision {
			return snap, nil
		}
	}
	tenantMetrics := s.metrics[user.TenantID]
	locked := make(map[string]*domain.Metric, len(tenantMetrics))
	for id, m := range tenantMetrics {
		locked[id] = cloneMetric(m)
	}
	snap := &domain.Snapshot{
		ID:              fmt.Sprintf("snap-%d", len(s.snapshots)+1),
		TenantID:        user.TenantID,
		PermissionHash:  permHash,
		CatalogRevision: s.catalogRevision[user.TenantID],
		CreatedAt:       time.Now().UTC().Format(time.RFC3339),
		Metrics:         locked,
	}
	s.snapshots[snap.ID] = snap
	return snap, nil
}

// CheckSnapshot 校验快照仍属于该租户且权限范围未变化，防止跨租户/越权拼接。
func (s *Store) CheckSnapshot(user *domain.User, snapshotID string) (*domain.Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snap, ok := s.snapshots[snapshotID]
	if !ok {
		return nil, fmt.Errorf("快照不存在: %s", snapshotID)
	}
	if snap.TenantID != user.TenantID {
		return nil, fmt.Errorf("拒绝跨租户访问快照")
	}
	if snap.PermissionHash != domain.PermissionHash(user.Permissions) {
		return nil, fmt.Errorf("权限范围已变化，快照锁定失效")
	}
	return snap, nil
}

func (s *Store) MetricFromSnapshot(snap *domain.Snapshot, metricID string) (*domain.Metric, error) {
	metric, ok := snap.Metrics[metricID]
	if !ok {
		return nil, fmt.Errorf("租户 %s 下不存在指标 %s（禁止跨租户拼接）", snap.TenantID, metricID)
	}
	return cloneMetric(metric), nil
}

// SnapshotStale 判断快照锁定的目录版本是否落后于当前实时目录。
func (s *Store) SnapshotStale(snap *domain.Snapshot) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.catalogRevision[snap.TenantID] != snap.CatalogRevision
}

// SaveAnswer 将一次问答历史写入独立 JSON 文件。
func (s *Store) SaveAnswer(answer *domain.Answer) error {
	if err := os.MkdirAll(s.historyDir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(answer, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(s.historyDir, answer.ID+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// History 读取落盘 JSON；仅返回当前租户的历史，天然不跨租户。
func (s *Store) History(user *domain.User) ([]*domain.Answer, error) {
	entries, err := os.ReadDir(s.historyDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []*domain.Answer{}, nil
		}
		return nil, err
	}
	out := make([]*domain.Answer, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.historyDir, entry.Name()))
		if err != nil {
			continue
		}
		var answer domain.Answer
		if err := json.Unmarshal(data, &answer); err != nil {
			continue
		}
		if answer.TenantID == user.TenantID {
			out = append(out, &answer)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out, nil
}
