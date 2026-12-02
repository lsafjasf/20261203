package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"metricqa/internal/domain"
)

func nowTS() string { return time.Now().UTC().Format(time.RFC3339) }

func (s *Store) bumpRevision(tenantID string) {
	s.catalogRevision[tenantID]++
}

// Rollback 把指标的当前生效版本回退到指定旧版本，并标记相关历史答案过期。
func (s *Store) Rollback(user *domain.User, metricID, targetVersionID string) (*domain.MetricVersion, error) {
	s.mu.Lock()
	metric, ok := s.metrics[user.TenantID][metricID]
	if !ok {
		s.mu.Unlock()
		return nil, fmt.Errorf("租户 %s 下不存在指标 %s", user.TenantID, metricID)
	}
	var target *domain.MetricVersion
	for _, v := range metric.Versions {
		if v.ID == targetVersionID {
			target = v
		}
	}
	if target == nil {
		s.mu.Unlock()
		return nil, fmt.Errorf("版本 %s 不属于指标 %s（禁止跨租户/跨指标拼接）", targetVersionID, metricID)
	}
	previous := metric.ActiveVersion()
	if previous != nil {
		previous.Status = "rolled-back"
		previous.EffectiveTo = nowTS()
	}
	target.Status = "active"
	target.EffectiveTo = ""
	target.UpdatedAt = nowTS()
	s.bumpRevision(user.TenantID)
	s.mu.Unlock()

	reason := fmt.Sprintf("指标 %s 已从 %s 回滚到 %s，旧快照答案过期", metricID, safeID(previous), targetVersionID)
	if err := s.markStale(user.TenantID, metricID, reason); err != nil {
		return nil, err
	}
	return target, nil
}

// ChangeOwner 只修改生效版本负责人；负责人变化同样令旧答案过期。
func (s *Store) ChangeOwner(user *domain.User, metricID, newOwner string) (string, error) {
	s.mu.Lock()
	metric, ok := s.metrics[user.TenantID][metricID]
	if !ok {
		s.mu.Unlock()
		return "", fmt.Errorf("租户 %s 下不存在指标 %s", user.TenantID, metricID)
	}
	active := metric.ActiveVersion()
	if active == nil {
		s.mu.Unlock()
		return "", fmt.Errorf("指标 %s 没有生效版本", metricID)
	}
	oldOwner := active.Owner
	active.Owner = newOwner
	active.UpdatedAt = nowTS()
	if active.Sources == nil {
		active.Sources = map[string]domain.Source{}
	}
	active.Sources["owner"] = domain.Source{
		System:        "owner-directory",
		RecordID:      metricID + "#" + active.ID,
		VersionID:     active.ID,
		EffectiveFrom: active.EffectiveFrom,
		Hash:          domain.ContentHash(newOwner),
		FetchedAt:     nowTS(),
	}
	s.bumpRevision(user.TenantID)
	s.mu.Unlock()

	reason := fmt.Sprintf("指标 %s 负责人由 %s 变更为 %s，旧快照答案过期", metricID, oldOwner, newOwner)
	if err := s.markStale(user.TenantID, metricID, reason); err != nil {
		return "", err
	}
	return oldOwner, nil
}

// Recalc 只重算受影响指标闭包：目标指标 + 依赖它的下游指标。
func (s *Store) Recalc(user *domain.User, rootMetricID string) ([]string, error) {
	s.mu.Lock()
	if _, ok := s.metrics[user.TenantID][rootMetricID]; !ok {
		s.mu.Unlock()
		return nil, fmt.Errorf("租户 %s 下不存在指标 %s", user.TenantID, rootMetricID)
	}
	affected := s.downstreamClosure(user.TenantID, rootMetricID)
	for _, id := range affected {
		active := s.metrics[user.TenantID][id].ActiveVersion()
		if active == nil {
			continue
		}
		active.CalcGeneration++
		// 本地 mock 重算：确定性调整，保证可重复、不依赖外部系统。
		active.Value = active.Value*1.01 + float64(active.CalcGeneration)
		active.UpdatedAt = nowTS()
	}
	s.bumpRevision(user.TenantID)
	s.mu.Unlock()

	reason := fmt.Sprintf("指标 %s 触发重算，影响闭包 %v，旧值答案过期", rootMetricID, affected)
	for _, id := range affected {
		if err := s.markStale(user.TenantID, id, reason); err != nil {
			return nil, err
		}
	}
	return affected, nil
}

// downstreamClosure 在租户目录内沿依赖边求闭包，绝不跨租户。
func (s *Store) downstreamClosure(tenantID, rootID string) []string {
	reverse := map[string][]string{}
	for id, m := range s.metrics[tenantID] {
		for _, dep := range m.Dependencies {
			reverse[dep] = append(reverse[dep], id)
		}
	}
	seen := map[string]bool{rootID: true}
	queue := []string{rootID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, next := range reverse[cur] {
			if !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sortStrings(out)
	return out
}

// markStale 重写历史 JSON 文件，只标记相关指标，其他指标答案保持新鲜。
func (s *Store) markStale(tenantID, metricID, reason string) error {
	entries, err := os.ReadDir(s.historyDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		path := filepath.Join(s.historyDir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var answer domain.Answer
		if err := json.Unmarshal(data, &answer); err != nil {
			continue
		}
		if answer.TenantID != tenantID || answer.MetricID != metricID || answer.Stale {
			continue
		}
		answer.Stale = true
		answer.StaleReason = reason
		updated, err := json.MarshalIndent(&answer, "", "  ")
		if err != nil {
			return err
		}
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, updated, 0o644); err != nil {
			return err
		}
		if err := os.Rename(tmp, path); err != nil {
			return err
		}
	}
	return nil
}

func safeID(v *domain.MetricVersion) string {
	if v == nil {
		return "none"
	}
	return v.ID
}
