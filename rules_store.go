package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

func adminMutableLayer(layer Layer) bool {
	return layer == LayerTenant || layer == LayerWorkflow
}

func protectedRule(rule Rule) bool {
	return rule.Layer == LayerPlatform || rule.Locked || !rule.Deletable || rule.NonDisableable
}

func (s *Store) findRuleLocked(id string) (Rule, int, Layer, *RuleFile, error) {
	for layer, file := range s.ruleFiles {
		for index := range file.Rules {
			if file.Rules[index].ID == id {
				return file.Rules[index], index, layer, file, nil
			}
		}
	}
	return Rule{}, -1, "", nil, ErrRuleNotFound
}

func (s *Store) CreateRule(actor string, input CreateRuleRequest) (Rule, VersionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !adminMutableLayer(input.Layer) {
		return Rule{}, VersionRecord{}, ErrUnsupportedLayer
	}
	input.ID = strings.TrimSpace(input.ID)
	if input.ID == "" || strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.Statement) == "" {
		return Rule{}, VersionRecord{}, fmt.Errorf("%w: id、name、statement 必填", ErrInvalidRuleChange)
	}
	if !validEffect(input.Effect) || len(input.Actions) == 0 {
		return Rule{}, VersionRecord{}, fmt.Errorf("%w: effect 或 actions 不合法", ErrInvalidRuleChange)
	}
	for _, file := range s.ruleFiles {
		for _, rule := range file.Rules {
			if rule.ID == input.ID {
				return Rule{}, VersionRecord{}, ErrRuleAlreadyExists
			}
		}
	}
	if strings.TrimSpace(actor) == "" {
		actor = "admin"
	}
	now := s.now()
	file := s.ruleFiles[input.Layer]
	priority := input.Priority
	if priority == 0 {
		priority = file.Priority + len(file.Rules) + 1
	}
	rule := Rule{
		ID:             input.ID,
		Layer:          input.Layer,
		Source:         fmt.Sprintf("admin:%s", actor),
		Name:           input.Name,
		Statement:      input.Statement,
		Actions:        append([]string(nil), input.Actions...),
		Effect:         input.Effect,
		Priority:       priority,
		Enabled:        true,
		Locked:         false,
		Deletable:      true,
		NonDisableable: false,
		Requirement:    input.Requirement,
		Conditions:     cloneConditions(input.Conditions),
		Reason:         input.Reason,
		Version:        fmt.Sprintf("admin-%s", now.Format("20060102-150405")),
		UpdatedAt:      now.Format(time.RFC3339),
	}
	file.Rules = append(file.Rules, rule)
	if err := s.persistRuleFileLocked(input.Layer); err != nil {
		return Rule{}, VersionRecord{}, err
	}
	record := s.newVersionRecordLocked(rule.ID, input.Layer, "create", actor, input.Reason, nil, &rule)
	s.versions.Records = append(s.versions.Records, record)
	if err := s.persistVersionsLocked(); err != nil {
		return Rule{}, VersionRecord{}, err
	}
	if err := s.addAuditLocked(actor, "rule.create", rule.ID, fmt.Sprintf("创建%s规则 %s", LayerDisplayName(input.Layer), rule.ID)); err != nil {
		return Rule{}, VersionRecord{}, err
	}
	return rule, record, nil
}

func (s *Store) UpdateRule(id string, patch RuleMutation) (Rule, VersionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	current, index, layer, file, err := s.findRuleLocked(id)
	if err != nil {
		return Rule{}, VersionRecord{}, err
	}
	if !adminMutableLayer(layer) {
		return Rule{}, VersionRecord{}, ErrUnsupportedLayer
	}
	if patch.Effect != "" && !validEffect(patch.Effect) {
		return Rule{}, VersionRecord{}, fmt.Errorf("%w: effect 不合法", ErrInvalidRuleChange)
	}
	if patch.Enabled != nil && current.IsHardLimit() && !*patch.Enabled {
		return Rule{}, VersionRecord{}, ErrProtectedRule
	}
	actor := strings.TrimSpace(patch.Actor)
	if actor == "" {
		actor = "admin"
	}
	before := current
	updated := current
	if patch.Name != "" {
		updated.Name = patch.Name
	}
	if patch.Statement != "" {
		updated.Statement = patch.Statement
	}
	if patch.Effect != "" {
		updated.Effect = patch.Effect
	}
	if patch.Priority != 0 {
		updated.Priority = patch.Priority
	}
	if patch.Enabled != nil {
		updated.Enabled = *patch.Enabled
	}
	if patch.Requirement != "" {
		updated.Requirement = patch.Requirement
	}
	if patch.Conditions != nil {
		updated.Conditions = cloneConditions(patch.Conditions)
	}
	if patch.Version != "" {
		updated.Version = patch.Version
	}
	updated.UpdatedAt = s.now().Format(time.RFC3339)
	file.Rules[index] = updated
	if err := s.persistRuleFileLocked(layer); err != nil {
		return Rule{}, VersionRecord{}, err
	}
	reason := patch.Reason
	if reason == "" {
		reason = "管理员更新规则"
	}
	record := s.newVersionRecordLocked(id, layer, "update", actor, reason, &before, &updated)
	s.versions.Records = append(s.versions.Records, record)
	if err := s.persistVersionsLocked(); err != nil {
		return Rule{}, VersionRecord{}, err
	}
	if err := s.addAuditLocked(actor, "rule.update", id, reason); err != nil {
		return Rule{}, VersionRecord{}, err
	}
	return updated, record, nil
}

func (s *Store) DeleteRule(id, actor, reason string) (Rule, VersionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	current, index, layer, file, err := s.findRuleLocked(id)
	if err != nil {
		return Rule{}, VersionRecord{}, err
	}
	if protectedRule(current) || !adminMutableLayer(layer) {
		return Rule{}, VersionRecord{}, ErrProtectedRule
	}
	if strings.TrimSpace(actor) == "" {
		actor = "admin"
	}
	if strings.TrimSpace(reason) == "" {
		reason = "管理员删除可变规则"
	}
	before := current
	file.Rules = append(file.Rules[:index], file.Rules[index+1:]...)
	if err := s.persistRuleFileLocked(layer); err != nil {
		return Rule{}, VersionRecord{}, err
	}
	record := s.newVersionRecordLocked(id, layer, "delete", actor, reason, &before, nil)
	s.versions.Records = append(s.versions.Records, record)
	if err := s.persistVersionsLocked(); err != nil {
		return Rule{}, VersionRecord{}, err
	}
	if err := s.addAuditLocked(actor, "rule.delete", id, reason); err != nil {
		return Rule{}, VersionRecord{}, err
	}
	return before, record, nil
}

func (s *Store) persistRuleFileLocked(layer Layer) error {
	return writeJSONAtomic(filepath.Join(s.dir, ruleFilePaths[layer]), s.ruleFiles[layer])
}

func (s *Store) persistVersionsLocked() error {
	return writeJSONAtomic(filepath.Join(s.dir, "rule_versions.json"), &s.versions)
}

func (s *Store) persistAuditLocked() error {
	return writeJSONAtomic(filepath.Join(s.dir, "audit_events.json"), &s.audit)
}

func (s *Store) addAuditLocked(actor, action, target, detail string) error {
	event := AuditEvent{
		ID:     fmt.Sprintf("AUDIT-%d-%d", s.now().UnixNano(), len(s.audit.Events)+1),
		At:     s.now(),
		Actor:  actor,
		Action: action,
		Target: target,
		Detail: detail,
	}
	s.audit.Events = append(s.audit.Events, event)
	return s.persistAuditLocked()
}

func (s *Store) newVersionRecordLocked(ruleID string, layer Layer, action, actor, reason string, before, after *Rule) VersionRecord {
	record := VersionRecord{
		ID:       fmt.Sprintf("VR-%d-%d", s.now().UnixNano(), len(s.versions.Records)+1),
		RuleID:   ruleID,
		Layer:    layer,
		Version:  "admin-change",
		Action:   action,
		Actor:    actor,
		Reason:   reason,
		At:       s.now(),
		File:     ruleFilePaths[layer],
		Before:   before,
		After:    after,
		Checksum: "",
	}
	if after != nil {
		record.Version = after.Version
		record.Checksum = ruleChecksum(*after)
		record.Summary = fmt.Sprintf("%s：%s", action, after.Name)
	} else if before != nil {
		record.Version = before.Version
		record.Checksum = ruleChecksum(*before)
		record.Summary = fmt.Sprintf("%s：%s", action, before.Name)
	}
	return record
}

func validEffect(effect Effect) bool {
	switch effect {
	case EffectAllow, EffectDeny, EffectRequire, EffectGuidance:
		return true
	default:
		return false
	}
}

func cloneConditions(input map[string]any) map[string]any {
	if input == nil {
		return nil
	}
	cloned := make(map[string]any, len(input))
	for key, value := range input {
		cloned[key] = value
	}
	return cloned
}

func ruleChecksum(rule Rule) string {
	contents, err := json.Marshal(rule)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(contents)
	return hex.EncodeToString(sum[:])[:12]
}
