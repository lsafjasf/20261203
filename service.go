package main

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

var ErrNotFound = errors.New("not found")

// Service 承载全部业务操作，保证写操作串行并落盘 JSON。
type Service struct {
	store *Store
	mu    sync.Mutex
	seq   int
}

func NewService(store *Store) *Service { return &Service{store: store} }

func (s *Service) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), s.seq)
}

func (s *Service) recordHistory(exp *Explanation, reason string, now time.Time) {
	s.store.History = append(s.store.History, HistoryEntry{
		RuleID:    exp.RuleID,
		Region:    exp.Region,
		Version:   exp.Version,
		Text:      exp.Text,
		Example:   exp.Example,
		Reason:    reason,
		CreatedAt: now,
	})
}

// AddRule 新建规则并立即为其计算说明。
func (s *Service) AddRule(rule *Rule) (*Rule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	rule.ID = s.nextID("rule")
	rule.Active = true
	rule.CreatedAt, rule.UpdatedAt = now, now
	s.store.Rules[rule.ID] = rule
	s.recomputeLocked(now)
	return rule, s.store.Save()
}

// Recompute 重算全部启用规则的说明；人工修改过的说明保持不变。
func (s *Service) Recompute() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recomputeLocked(time.Now())
	return s.store.Save()
}

func (s *Service) recomputeLocked(now time.Time) {
	rules := s.sortedRulesLocked()
	for _, rule := range rules {
		if !rule.Active {
			continue
		}
		for _, region := range rule.Regions {
			id := explanationID(rule.ID, region)
			exp := s.store.Explanations[id]
			if exp != nil && exp.ManualEdit {
				continue // 员工修改不能被重算覆盖
			}
			text := ComputeText(rule, region, rules)
			example := MockExample(rule, region)
			if exp == nil {
				exp = &Explanation{ID: id, RuleID: rule.ID, Region: region, Version: 0}
				s.store.Explanations[id] = exp
			}
			if exp.Text == text && exp.Example == example && !exp.Affected {
				continue
			}
			exp.Text, exp.Example = text, example
			exp.Affected = false
			exp.Version++
			exp.UpdatedAt = now
			s.recordHistory(exp, "recompute", now)
		}
	}
}

// DeactivateRule 停用规则，只标记受影响说明，不删除、不重写。
func (s *Service) DeactivateRule(ruleID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rule, ok := s.store.Rules[ruleID]
	if !ok {
		return ErrNotFound
	}
	now := time.Now()
	rule.Prev = &Snapshot{Active: rule.Active, Start: rule.Start, End: rule.End}
	rule.Active = false
	rule.UpdatedAt = now
	s.markAffectedLocked(ruleID, "deactivate", now)
	return s.store.Save()
}

// ChangePeriod 修改生效期，同样只标记受影响说明。
func (s *Service) ChangePeriod(ruleID string, start, end time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rule, ok := s.store.Rules[ruleID]
	if !ok {
		return ErrNotFound
	}
	now := time.Now()
	rule.Prev = &Snapshot{Active: rule.Active, Start: rule.Start, End: rule.End}
	rule.Start, rule.End = start, end
	rule.UpdatedAt = now
	s.markAffectedLocked(ruleID, "period-change", now)
	return s.store.Save()
}

func (s *Service) markAffectedLocked(ruleID, reason string, now time.Time) {
	for _, exp := range s.store.Explanations {
		if exp.RuleID != ruleID || exp.Affected {
			continue
		}
		exp.Affected = true
		exp.Version++
		exp.UpdatedAt = now
		s.recordHistory(exp, reason, now)
	}
}

// RevokeRule 撤销最近一次停用/生效期变化：恢复规则旧状态，并把受影响说明
// 恢复到变化前的历史版本。
func (s *Service) RevokeRule(ruleID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rule, ok := s.store.Rules[ruleID]
	if !ok {
		return ErrNotFound
	}
	if rule.Prev == nil {
		return errors.New("rule has no change to revoke")
	}
	now := time.Now()
	rule.Active = rule.Prev.Active
	rule.Start = rule.Prev.Start
	rule.End = rule.Prev.End
	rule.Prev = nil
	rule.UpdatedAt = now

	for _, exp := range s.store.Explanations {
		if exp.RuleID != ruleID {
			continue
		}
		if prev, ok := s.previousVersionLocked(exp); ok {
			exp.Text, exp.Example = prev.Text, prev.Example
		}
		exp.Affected = false
		exp.Version++
		exp.UpdatedAt = now
		s.recordHistory(exp, "revoke", now)
	}
	return s.store.Save()
}

// previousVersionLocked 找到该说明被标记受影响之前的最近一个内容版本。
func (s *Service) previousVersionLocked(exp *Explanation) (HistoryEntry, bool) {
	for i := len(s.store.History) - 1; i >= 0; i-- {
		h := s.store.History[i]
		if h.RuleID != exp.RuleID || h.Region != exp.Region {
			continue
		}
		if h.Reason == "recompute" || h.Reason == "manual-edit" {
			return h, true
		}
	}
	return HistoryEntry{}, false
}

// EditExplanation 员工人工修改说明，标记为 ManualEdit，之后重算不得覆盖。
func (s *Service) EditExplanation(expID, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.store.Explanations[expID]
	if !ok {
		return ErrNotFound
	}
	now := time.Now()
	exp.Text = text
	exp.ManualEdit = true
	exp.Affected = false
	exp.Version++
	exp.UpdatedAt = now
	s.recordHistory(exp, "manual-edit", now)
	return s.store.Save()
}

// AddException 新增例外，解释文案由本地 mock 生成。
func (s *Service) AddException(ruleID, region, subject string) (*Exception, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rule, ok := s.store.Rules[ruleID]
	if !ok {
		return nil, ErrNotFound
	}
	exc := &Exception{
		ID:        s.nextID("exc"),
		RuleID:    ruleID,
		Region:    region,
		Subject:   subject,
		CreatedAt: time.Now(),
	}
	exc.Explanation = MockExceptionExplanation(exc, rule)
	s.store.Exceptions[exc.ID] = exc
	return exc, s.store.Save()
}

// State 是给员工说明页的一次性快照。
type State struct {
	Rules        []*Rule         `json:"rules"`
	Explanations []*Explanation  `json:"explanations"`
	Exceptions   []*Exception    `json:"exceptions"`
	Conflicts    []ConflictGroup `json:"conflicts"`
}

func (s *Service) GetState() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return State{
		Rules:        s.sortedRulesLocked(),
		Explanations: s.sortedExplanationsLocked(),
		Exceptions:   s.sortedExceptionsLocked(),
		Conflicts:    DetectConflicts(s.store.Rules),
	}
}

func (s *Service) HistoryFor(ruleID string) []HistoryEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []HistoryEntry
	for _, h := range s.store.History {
		if h.RuleID == ruleID {
			out = append(out, h)
		}
	}
	return out
}

func (s *Service) sortedRulesLocked() []*Rule {
	out := make([]*Rule, 0, len(s.store.Rules))
	for _, r := range s.store.Rules {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s *Service) sortedExplanationsLocked() []*Explanation {
	out := make([]*Explanation, 0, len(s.store.Explanations))
	for _, e := range s.store.Explanations {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) sortedExceptionsLocked() []*Exception {
	out := make([]*Exception, 0, len(s.store.Exceptions))
	for _, e := range s.store.Exceptions {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
