package main

import "fmt"

func (s *Service) Prefill(id, pageID string, revealSensitive bool) (*PrefillResult, error) {
	if _, exists := s.schema.Pages[pageID]; !exists {
		return nil, notFound("页面不存在")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	draft, err := s.store.LoadDraft(id)
	if err != nil {
		return nil, err
	}
	current := make(map[string]any, len(draft.Fields))
	for key, state := range draft.Fields {
		if state != nil {
			current[key] = state.Value
		}
	}
	result := &PrefillResult{
		DraftID:     id,
		Page:        pageID,
		Source:      "local-mock",
		GeneratedAt: nowUTC(),
		Candidates:  []PrefillCandidate{},
	}
	for _, field := range s.schema.PageFields(pageID) {
		state := draft.Fields[field.Key]
		if state != nil && state.Confirmed {
			continue
		}
		value := mockPrefillValue(field.Key, current)
		if value == nil {
			continue
		}
		normalized, err := normalizeValue(field, value)
		if err != nil || isEmptyValue(normalized) {
			continue
		}
		candidate := PrefillCandidate{
			FieldKey:   field.Key,
			Label:      field.Label,
			Value:      normalized,
			Confidence: 0.72 + float64(len(field.Key)%5)/20,
			Reason:     "由本地 mock 示例资料生成，采用前请核对",
		}
		if field.Sensitive && !revealSensitive {
			candidate.Value = maskedDisplay(field, normalized)
			candidate.Masked = true
		}
		result.Candidates = append(result.Candidates, candidate)
	}
	return result, nil
}

func mockPrefillValue(key string, current map[string]any) any {
	switch key {
	case "full_name":
		return firstNonEmpty(current["full_name"], "林知夏")
	case "national_id":
		return firstNonEmpty(current["national_id"], "310101199001011234")
	case "date_of_birth":
		return firstNonEmpty(current["date_of_birth"], "1990-01-01")
	case "email":
		return "lin.zhixia@example.local"
	case "phone":
		return firstNonEmpty(current["phone"], "13800001234")
	case "address":
		return firstNonEmpty(current["address"], "上海市浦东新区海棠路 18 号 3 栋 502")
	case "city":
		return firstNonEmpty(current["city"], "上海")
	case "postal_code":
		return firstNonEmpty(current["postal_code"], "200120")
	case "housing_status":
		return firstNonEmpty(current["housing_status"], "family")
	case "employment_status":
		return firstNonEmpty(current["employment_status"], "employed")
	case "employer":
		return firstNonEmpty(current["employer"], "本地示例科技有限公司")
	case "monthly_income":
		if value, ok := current["monthly_income"].(float64); ok && value > 0 {
			return value
		}
		return 8800.0
	case "household_size":
		if value, ok := current["household_size"].(float64); ok && value > 0 {
			return value
		}
		return 2.0
	case "dependents":
		if value, ok := current["dependents"].(float64); ok && value >= 0 {
			return value
		}
		return 1.0
	case "declaration_accepted":
		return true
	case "signature_name":
		return firstNonEmpty(current["full_name"], "林知夏")
	default:
		return fmt.Sprintf("mock-%s", key)
	}
}

func firstNonEmpty(values ...any) any {
	for _, value := range values {
		if !isEmptyValue(value) {
			return value
		}
	}
	return nil
}
