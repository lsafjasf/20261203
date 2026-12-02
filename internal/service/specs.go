package service

import (
	"fmt"
	"sort"

	"specdiff/internal/apperr"
	"specdiff/internal/fingerprint"
	"specdiff/internal/model"
	"specdiff/internal/normalize"
)

func (s *Service) UpdateSpec() (SpecActionResult, error) {
	return s.moveSpec("update")
}

func (s *Service) RollbackSpec() (SpecActionResult, error) {
	return s.moveSpec("rollback")
}

func (s *Service) moveSpec(direction string) (SpecActionResult, error) {
	runtime := s.store.Runtime()
	from, ok := s.specByID(runtime.ActiveSpecVersionID)
	if !ok {
		return SpecActionResult{}, apperr.New("invalid_spec", "当前规格版本不存在")
	}
	position := s.specPosition(from.ID)
	targetPosition := position + 1
	if direction == "rollback" {
		targetPosition = position - 1
	}
	if targetPosition < 0 || targetPosition >= len(s.catalog.SpecVersions) {
		action := "推进"
		if direction == "rollback" {
			action = "回滚"
		}
		return SpecActionResult{}, apperr.New("spec_boundary", "已经无法继续%s规格版本", action)
	}
	target := s.catalog.SpecVersions[targetPosition]
	now := s.nowString()
	event := model.SpecEvent{
		ID:                   "evt_" + fingerprint.Short("spec-event", direction, from.ID, target.ID, now)[:12],
		Type:                 direction,
		FromSpecVersionID:    from.ID,
		ToSpecVersionID:      target.ID,
		At:                   now,
		AffectedFields:       changedFieldKeys(from, target),
		ExpiredConclusionIDs: []string{},
		RestoredDiffIDs:      []string{},
	}

	if direction == "update" {
		expired, err := s.expireAffectedConclusions(from, target, now)
		if err != nil {
			return SpecActionResult{}, err
		}
		event.ExpiredConclusionIDs = expired
	} else {
		event.RestoredDiffIDs = s.restoredDiffIDs(target.ID)
	}

	runtime.ActiveSpecVersionID = target.ID
	runtime.Events = append(runtime.Events, event)
	if err := s.store.SetRuntime(runtime); err != nil {
		return SpecActionResult{}, err
	}
	return SpecActionResult{Event: event, Runtime: runtime, ActiveSpec: target}, nil
}

func (s *Service) specPosition(id string) int {
	for index, spec := range s.catalog.SpecVersions {
		if spec.ID == id {
			return index
		}
	}
	return -1
}

func changedFieldKeys(from, to model.SpecVersion) []string {
	definitions := make(map[string]string)
	for _, field := range from.Fields {
		definitions[field.Key] = fingerprint.FieldDefinition(field)
	}
	target := make(map[string]string)
	for _, field := range to.Fields {
		target[field.Key] = fingerprint.FieldDefinition(field)
	}
	keys := make(map[string]bool)
	for key := range definitions {
		keys[key] = true
	}
	for key := range target {
		keys[key] = true
	}
	changed := make([]string, 0)
	for key := range keys {
		if definitions[key] != target[key] {
			changed = append(changed, key)
		}
	}
	sort.Strings(changed)
	return changed
}

func (s *Service) expireAffectedConclusions(from, to model.SpecVersion, now string) ([]string, error) {
	changed := make(map[string]bool)
	for _, key := range changedFieldKeys(from, to) {
		changed[key] = true
	}
	conclusions := s.store.Conclusions()
	expired := make([]string, 0)
	for index := range conclusions {
		conclusion := &conclusions[index]
		if conclusion.State != "active" || conclusion.Context.SpecVersionID != from.ID {
			continue
		}
		reason := ""
		if changed[conclusion.FieldKey] {
			reason = fmt.Sprintf("规格 %s 更新改变了字段定义", to.Label)
		} else if s.conclusionEvidenceChanged(*conclusion, to) {
			reason = fmt.Sprintf("规格 %s 下字段证据发生变化", to.Label)
		}
		if reason == "" {
			continue
		}
		conclusion.State = "expired"
		conclusion.ExpiredReason = reason
		conclusion.UpdatedAt = now
		expired = append(expired, conclusion.ID)
	}
	if len(expired) > 0 {
		if err := s.store.ReplaceConclusions(conclusions); err != nil {
			return nil, err
		}
	}
	return expired, nil
}

func (s *Service) conclusionEvidenceChanged(conclusion model.Conclusion, spec model.SpecVersion) bool {
	product, productOK := s.productByID(conclusion.Context.ProductID)
	baseline, baselineOK := s.store.Baseline(conclusion.Context.BaselineID)
	if !productOK || !baselineOK || baseline.SpecVersionID != spec.ID {
		return false
	}
	productFields, ok := product.Fields[spec.ID]
	if !ok {
		return false
	}
	def, ok := fieldByKey(spec, conclusion.FieldKey)
	if !ok {
		return true
	}
	productValue := normalize.Field(def, productFields[def.Key]).Value
	baselineValue := normalize.Field(def, baseline.Values[def.Key]).Value
	return fingerprint.Evidence(def, productValue, baselineValue) != conclusion.EvidenceHash
}

func (s *Service) restoredDiffIDs(specID string) []string {
	latest := make(map[string]model.DiffSnapshot)
	for _, snapshot := range s.store.Snapshots() {
		if snapshot.Context.SpecVersionID != specID {
			continue
		}
		key := snapshot.Context.ProductID + "\x1f" + snapshot.Context.BaselineID
		latest[key] = snapshot
	}
	keys := make([]string, 0, len(latest))
	for key := range latest {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	ids := make([]string, 0, len(keys))
	for _, key := range keys {
		ids = append(ids, latest[key].ID)
	}
	return ids
}
