package main

import "fmt"

// MockProvider 从 data/mock_alternatives.json 读取本地模拟的替代方案与影响说明。
// 真实环境中这里会替换为风险评估 / 方案推荐服务；当前不发起任何网络请求。

// alternativesLocked 按 制度版本 + 主题 选择 mock 方案集；
// 主题无精确匹配时回退到该版本的第一组方案，保证重算始终有结果。
func (s *Store) alternativesLocked(policyID, version, topic string) ([]Alternative, string, string) {
	sets := s.cfg.Mock.Sets
	var exact, fallback *AlternativeSet
	for i := range sets {
		set := &sets[i]
		if set.PolicyID != policyID || set.PolicyVersion != version {
			continue
		}
		if fallback == nil {
			fallback = set
		}
		if set.Topic == topic {
			exact = set
			break
		}
	}
	set := exact
	matchKind := "topic"
	if set == nil {
		set = fallback
		matchKind = "version-fallback"
	}
	if set == nil {
		return []Alternative{}, "", fmt.Sprintf("mock_alternatives.json#missing(%s@%s,%s)", policyID, version, topic)
	}
	alts := append([]Alternative(nil), set.Alternatives...)
	source := fmt.Sprintf("mock_alternatives.json#%s[%s@%s/%s]", matchKind, policyID, version, set.Topic)
	return alts, set.ImpactNote, source
}

// Topics 返回前端表单使用的主题选项。
func (s *Store) Topics() []Topic {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Topic(nil), s.cfg.Mock.Topics...)
}

// MockAlternatives 是 GET /api/mock/alternatives 的对外入口。
func (s *Store) MockAlternatives(policyID, version, topic string) ([]Alternative, string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.alternativesLocked(policyID, version, topic)
}
