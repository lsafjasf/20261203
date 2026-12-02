package service

import (
	"encoding/json"
	"strings"

	"specdiff/internal/apperr"
	"specdiff/internal/fingerprint"
	"specdiff/internal/model"
	"specdiff/internal/normalize"
)

func (s *Service) Compare(req CompareRequest) (*model.ComparisonResult, error) {
	spec, product, baseline, err := s.resolveComparison(req)
	if err != nil {
		return nil, err
	}
	context := model.ComparisonContext{
		ProductID:     product.ID,
		BaselineID:    baseline.ID,
		SpecVersionID: spec.ID,
	}
	binding := s.buildBinding(spec, product, baseline)
	emptyProductFields := model.FieldSet{}
	productFields, hasProductFields := product.Fields[spec.ID]
	if hasProductFields {
		emptyProductFields = productFields
	}
	fields := s.computeFields(spec, product, baseline, emptyProductFields, context, !binding.Mixed)
	comparisonKey := "cmp_" + fingerprint.Short("comparison", product.ID, baseline.ID, spec.ID)
	result := &model.ComparisonResult{
		ID:            comparisonKey,
		Context:       context,
		ComparisonKey: comparisonKey,
		Status:        "comparable",
		Binding:       binding,
		Fields:        fields,
		GeneratedAt:   s.nowString(),
	}

	if binding.Mixed {
		result.Status = "incomparable"
		result.Reason = "mixed_versions"
		result.Fields = clearAnnotations(result.Fields)
		return result, nil
	}

	if req.SnapshotID != "" {
		snapshot, found := s.store.FindSnapshot(req.SnapshotID)
		if !found || snapshot.Context != context {
			return nil, apperr.New("invalid_snapshot", "历史差异 %q 不存在或不属于当前比较条件", req.SnapshotID)
		}
		s.applySnapshot(result, snapshot)
		return result, nil
	}

	if !req.Refresh {
		if snapshot, found := s.store.LatestSnapshot(context, baseline.Revision); found {
			s.applySnapshot(result, snapshot)
			return result, nil
		}
	}

	contentHash := diffContentHash(fields)
	if snapshot, found := s.store.LatestSnapshot(context, baseline.Revision); found && snapshot.ContentHash == contentHash {
		s.applySnapshot(result, snapshot)
		return result, nil
	}

	now := s.nowString()
	snapshot := model.DiffSnapshot{
		ID:               "diff_" + fingerprint.Short("snapshot", product.ID, baseline.ID, spec.ID, contentHash, now)[:12],
		Context:          context,
		ComparisonKey:    comparisonKey,
		SpecVersionLabel: spec.Label,
		BaselineName:     baseline.Name,
		ProductName:      product.Name,
		BaselineRevision: baseline.Revision,
		CreatedAt:        now,
		ContentHash:      contentHash,
		Fields:           clearAnnotations(fields),
	}
	if err := s.store.AddSnapshot(snapshot); err != nil {
		return nil, err
	}
	result.ID = snapshot.ID
	result.Snapshot = &snapshot
	result.GeneratedAt = now
	s.attachAnnotations(result)
	return result, nil
}

func (s *Service) resolveComparison(req CompareRequest) (model.SpecVersion, model.Product, model.Baseline, error) {
	specID := strings.TrimSpace(req.SpecVersionID)
	if specID == "" {
		specID = s.store.Runtime().ActiveSpecVersionID
	}
	spec, ok := s.specByID(specID)
	if !ok {
		return model.SpecVersion{}, model.Product{}, model.Baseline{}, apperr.New("invalid_spec", "规格版本 %q 不存在", specID)
	}
	product, ok := s.productByID(req.ProductID)
	if !ok {
		return model.SpecVersion{}, model.Product{}, model.Baseline{}, apperr.New("invalid_product", "产品 %q 不存在", req.ProductID)
	}
	baseline, ok := s.store.Baseline(req.BaselineID)
	if !ok {
		return model.SpecVersion{}, model.Product{}, model.Baseline{}, apperr.New("invalid_baseline", "比较基准 %q 不存在", req.BaselineID)
	}
	return spec, product, baseline, nil
}

func (s *Service) buildBinding(spec model.SpecVersion, product model.Product, baseline model.Baseline) model.VersionBinding {
	mismatches := []model.VersionMismatch{}
	productVersion := spec.ID
	if _, ok := product.Fields[spec.ID]; !ok {
		productVersion = ""
		mismatches = append(mismatches, model.VersionMismatch{
			Source:   "product",
			Expected: spec.ID,
			Actual:   "无字段集",
			Message:  "产品说明没有该规格版本的字段数据",
		})
	}
	if baseline.SpecVersionID != spec.ID {
		mismatches = append(mismatches, model.VersionMismatch{
			Source:   "baseline",
			Expected: spec.ID,
			Actual:   baseline.SpecVersionID,
			Message:  "比较基准来自不同规格版本，不能直接比较",
		})
	}
	return model.VersionBinding{
		SpecVersionID:       spec.ID,
		SpecVersionLabel:    spec.Label,
		BaselineID:          baseline.ID,
		BaselineName:        baseline.Name,
		BaselineSpecVersion: baseline.SpecVersionID,
		BaselineManual:      baseline.Manual,
		ProductID:           product.ID,
		ProductName:         product.Name,
		ProductSpecVersion:  productVersion,
		Mixed:               len(mismatches) > 0,
		Mismatches:          mismatches,
	}
}

func (s *Service) computeFields(
	spec model.SpecVersion,
	product model.Product,
	baseline model.Baseline,
	productFields model.FieldSet,
	context model.ComparisonContext,
	annotate bool,
) []model.FieldComparison {
	fields := make([]model.FieldComparison, 0, len(spec.Fields))
	for _, def := range spec.Fields {
		productRaw := productFields[def.Key]
		baselineRaw := baseline.Values[def.Key]
		productValue := normalize.Field(def, productRaw)
		baselineValue := normalize.Field(def, baselineRaw)
		status := comparisonStatus(productRaw, baselineRaw, productValue.Value, baselineValue.Value)
		warnings := make([]string, 0, 4)
		for _, warning := range productValue.Warnings {
			warnings = append(warnings, "产品："+warning)
		}
		for _, warning := range baselineValue.Warnings {
			warnings = append(warnings, "基准："+warning)
		}
		comparison := model.FieldComparison{
			Key:                 def.Key,
			Label:               def.Label,
			Unit:                def.Unit,
			ProductRaw:          productRaw,
			BaselineRaw:         baselineRaw,
			ProductNormalized:   productValue.Value,
			BaselineNormalized:  baselineValue.Value,
			Status:              status,
			FieldDefinitionHash: fingerprint.FieldDefinition(def),
			EvidenceHash:        fingerprint.Evidence(def, productValue.Value, baselineValue.Value),
			Warnings:            warnings,
		}
		if status != "equal" {
			comparison.Candidate = s.candidateFor(spec.ID, product.ID, baseline.ID, def.Key)
		}
		if annotate {
			comparison.Conflict = s.store.LatestConflict(context, def.Key)
			comparison.Conclusion = s.store.LatestConclusion(context, def.Key)
		}
		fields = append(fields, comparison)
	}
	return fields
}

func comparisonStatus(productRaw, baselineRaw, productValue, baselineValue string) string {
	productMissing := strings.TrimSpace(productRaw) == ""
	baselineMissing := strings.TrimSpace(baselineRaw) == ""
	switch {
	case productMissing && baselineMissing:
		return "missing_both"
	case productMissing:
		return "missing_product"
	case baselineMissing:
		return "missing_baseline"
	case productValue == baselineValue:
		return "equal"
	default:
		return "different"
	}
}

func clearAnnotations(fields []model.FieldComparison) []model.FieldComparison {
	result := make([]model.FieldComparison, len(fields))
	copy(result, fields)
	for index := range result {
		result[index].Conflict = nil
		result[index].Conclusion = nil
	}
	return result
}

func (s *Service) attachAnnotations(result *model.ComparisonResult) {
	for index := range result.Fields {
		key := result.Fields[index].Key
		result.Fields[index].Conflict = s.store.LatestConflict(result.Context, key)
		result.Fields[index].Conclusion = s.store.LatestConclusion(result.Context, key)
	}
}

func (s *Service) applySnapshot(result *model.ComparisonResult, snapshot model.DiffSnapshot) {
	result.ID = snapshot.ID
	result.Status = "comparable"
	result.Fields = append([]model.FieldComparison(nil), snapshot.Fields...)
	result.Snapshot = &snapshot
	result.GeneratedAt = s.nowString()
	s.attachAnnotations(result)
	restored, eventID := s.restoredByEvent(snapshot)
	result.Restored = restored
	result.RestoredEvent = eventID
}

func (s *Service) restoredByEvent(snapshot model.DiffSnapshot) (bool, string) {
	runtime := s.store.Runtime()
	for index := len(runtime.Events) - 1; index >= 0; index-- {
		event := runtime.Events[index]
		if event.Type != "rollback" || event.ToSpecVersionID != snapshot.Context.SpecVersionID {
			continue
		}
		for _, id := range event.RestoredDiffIDs {
			if id == snapshot.ID {
				return true, event.ID
			}
		}
	}
	return false, ""
}

func diffContentHash(fields []model.FieldComparison) string {
	type contentField struct {
		Key      string `json:"key"`
		Product  string `json:"product"`
		Baseline string `json:"baseline"`
		Status   string `json:"status"`
	}
	content := make([]contentField, 0, len(fields))
	for _, field := range fields {
		content = append(content, contentField{
			Key:      field.Key,
			Product:  field.ProductNormalized,
			Baseline: field.BaselineNormalized,
			Status:   field.Status,
		})
	}
	raw, _ := json.Marshal(content)
	return fingerprint.Hash("diff-content", string(raw))
}
