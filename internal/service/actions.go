package service

import (
	"strings"
	"unicode/utf8"

	"specdiff/internal/apperr"
	"specdiff/internal/fingerprint"
	"specdiff/internal/model"
	"specdiff/internal/store"
)

var allowedVerdicts = map[string]bool{
	"confirmed_diff": true,
	"not_a_diff":     true,
	"needs_review":   true,
}

func (s *Service) CreateConclusion(req ConclusionRequest) (model.Conclusion, error) {
	req.Note = strings.TrimSpace(req.Note)
	if req.Note == "" {
		return model.Conclusion{}, apperr.New("invalid_conclusion", "人工结论必须填写说明")
	}
	if !allowedVerdicts[req.Verdict] {
		return model.Conclusion{}, apperr.New("invalid_verdict", "未知结论类型 %q", req.Verdict)
	}
	if utf8.RuneCountInString(req.Note) > 2000 {
		return model.Conclusion{}, apperr.New("invalid_conclusion", "人工结论不能超过 2000 字")
	}

	result, err := s.Compare(CompareRequest{
		ProductID:     req.ProductID,
		BaselineID:    req.BaselineID,
		SpecVersionID: req.SpecVersionID,
	})
	if err != nil {
		return model.Conclusion{}, err
	}
	if result.Status != "comparable" {
		return model.Conclusion{}, apperr.New("mixed_versions", "混用规格版本时不能写入人工结论")
	}
	field := findField(result.Fields, req.FieldKey)
	if field == nil {
		return model.Conclusion{}, apperr.New("invalid_field", "规格版本中没有字段 %q", req.FieldKey)
	}

	now := s.nowString()
	id := "con_" + fingerprint.Short("conclusion", result.Context.ProductID, result.Context.BaselineID, result.Context.SpecVersionID, req.FieldKey, now)[:12]
	conclusions := s.store.Conclusions()
	for index := range conclusions {
		if conclusions[index].Context == result.Context && conclusions[index].FieldKey == req.FieldKey && conclusions[index].State == "active" {
			conclusions[index].State = "superseded"
			conclusions[index].SupersededBy = id
			conclusions[index].UpdatedAt = now
		}
	}
	conclusion := model.Conclusion{
		ID:           id,
		Context:      result.Context,
		FieldKey:     req.FieldKey,
		Verdict:      req.Verdict,
		Note:         req.Note,
		EvidenceHash: field.EvidenceHash,
		State:        "active",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	conclusions = append(conclusions, conclusion)
	if err := s.store.ReplaceConclusions(conclusions); err != nil {
		return model.Conclusion{}, err
	}
	return conclusion, nil
}

func (s *Service) CreateConflict(req ConflictRequest) (model.Conflict, error) {
	req.Description = strings.TrimSpace(req.Description)
	if req.Description == "" {
		return model.Conflict{}, apperr.New("invalid_conflict", "冲突描述不能为空")
	}
	if utf8.RuneCountInString(req.Description) > 2000 {
		return model.Conflict{}, apperr.New("invalid_conflict", "冲突描述不能超过 2000 字")
	}
	result, err := s.Compare(CompareRequest{
		ProductID:     req.ProductID,
		BaselineID:    req.BaselineID,
		SpecVersionID: req.SpecVersionID,
	})
	if err != nil {
		return model.Conflict{}, err
	}
	if result.Status != "comparable" {
		return model.Conflict{}, apperr.New("mixed_versions", "混用规格版本时不能记录冲突")
	}
	field := findField(result.Fields, req.FieldKey)
	if field == nil {
		return model.Conflict{}, apperr.New("invalid_field", "规格版本中没有字段 %q", req.FieldKey)
	}
	now := s.nowString()
	conflict := model.Conflict{
		ID:           "cf_" + fingerprint.Short("conflict", result.Context.ProductID, result.Context.BaselineID, result.Context.SpecVersionID, req.FieldKey, now)[:12],
		Context:      result.Context,
		FieldKey:     req.FieldKey,
		Description:  req.Description,
		EvidenceHash: field.EvidenceHash,
		State:        "open",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.store.AddConflict(conflict); err != nil {
		return model.Conflict{}, err
	}
	return conflict, nil
}

func (s *Service) ResolveConflict(id string) (model.Conflict, error) {
	conflict, err := s.store.ResolveConflict(id, s.nowString())
	if err != nil {
		if err == store.ErrNotFound {
			return model.Conflict{}, apperr.New("conflict_not_found", "冲突记录 %q 不存在", id)
		}
		return model.Conflict{}, err
	}
	return conflict, nil
}

func (s *Service) RegenerateBaseline(id string, req RegenerateBaselineRequest) (RegenerateBaselineResult, error) {
	baseline, ok := s.store.Baseline(id)
	if !ok {
		return RegenerateBaselineResult{}, apperr.New("invalid_baseline", "比较基准 %q 不存在", id)
	}
	if baseline.Manual || baseline.Locked {
		return RegenerateBaselineResult{
			Baseline:  baseline,
			Preserved: true,
			Message:   "人工基准已锁定，重新生成不会覆盖现有字段值",
		}, nil
	}
	specID := strings.TrimSpace(req.SpecVersionID)
	if specID == "" {
		specID = s.store.Runtime().ActiveSpecVersionID
	}
	if _, ok := s.specByID(specID); !ok {
		return RegenerateBaselineResult{}, apperr.New("invalid_spec", "规格版本 %q 不存在", specID)
	}
	seed, ok := s.baselineSeed(id)
	if !ok {
		return RegenerateBaselineResult{}, apperr.New("baseline_seed_missing", "本地 mock 中没有基准 %q 的生成源", id)
	}
	values, ok := seed.FieldSets[specID]
	if !ok {
		return RegenerateBaselineResult{}, apperr.New("baseline_version_unavailable", "本地 mock 没有为 %s 提供该基准的字段", specID)
	}
	updated, err := s.store.UpdateBaseline(id, func(baseline *model.Baseline) error {
		baseline.SpecVersionID = specID
		baseline.Values = cloneValues(values)
		baseline.Revision++
		baseline.UpdatedAt = s.nowString()
		return nil
	})
	if err != nil {
		return RegenerateBaselineResult{}, err
	}
	return RegenerateBaselineResult{
		Baseline:  updated,
		Preserved: false,
		Message:   "已从本地 mock 重新生成基准字段",
	}, nil
}

func (s *Service) UpdateBaseline(id string, req BaselineUpdateRequest) (model.Baseline, error) {
	specID := strings.TrimSpace(req.SpecVersionID)
	spec, ok := s.specByID(specID)
	if !ok {
		return model.Baseline{}, apperr.New("invalid_spec", "规格版本 %q 不存在", specID)
	}
	if len(req.Values) == 0 {
		return model.Baseline{}, apperr.New("invalid_baseline_values", "至少要提交一个字段值")
	}
	for key := range req.Values {
		if _, ok := fieldByKey(spec, key); !ok {
			return model.Baseline{}, apperr.New("invalid_field", "规格版本中没有字段 %q", key)
		}
	}
	updated, err := s.store.UpdateBaseline(id, func(baseline *model.Baseline) error {
		values := cloneValues(baseline.Values)
		for key, value := range req.Values {
			values[key] = value
		}
		baseline.SpecVersionID = specID
		baseline.Values = values
		baseline.Manual = true
		baseline.Locked = true
		baseline.Revision++
		baseline.UpdatedAt = s.nowString()
		return nil
	})
	if err != nil {
		if err == store.ErrNotFound {
			return model.Baseline{}, apperr.New("invalid_baseline", "比较基准 %q 不存在", id)
		}
		return model.Baseline{}, err
	}
	return updated, nil
}

func (s *Service) Conclusions() []model.Conclusion {
	return s.store.Conclusions()
}

func (s *Service) Baselines() []model.Baseline {
	return s.store.Baselines()
}

func (s *Service) Conflicts() []model.Conflict {
	return s.store.Conflicts()
}

func findField(fields []model.FieldComparison, key string) *model.FieldComparison {
	for index := range fields {
		if fields[index].Key == key {
			return &fields[index]
		}
	}
	return nil
}
