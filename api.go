package main

import (
	"errors"
	"net/http"
)

func (s *Server) handleSessionGet(w http.ResponseWriter, r *http.Request) {
	role := "viewer"
	if isAdminRequest(r) {
		role = "admin"
	}
	writeJSON(w, http.StatusOK, map[string]string{"role": role})
}

func (s *Server) handleSessionSet(w http.ResponseWriter, r *http.Request) {
	var session SessionRequest
	if err := decodeJSON(w, r, &session); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_SESSION", "请求体必须是合法 JSON。")
		return
	}
	role := "viewer"
	if session.Role == "admin" {
		role = "admin"
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "rule_console_role",
		Value:    role,
		Path:     "/",
		MaxAge:   24 * 60 * 60,
		SameSite: http.SameSiteLaxMode,
		HttpOnly: true,
	})
	writeJSON(w, http.StatusOK, map[string]string{"role": role})
}

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	layer := Layer(r.URL.Query().Get("layer"))
	rules := s.store.Rules()
	if layer != "" {
		if !validLayer(layer) {
			writeAPIError(w, http.StatusBadRequest, "INVALID_LAYER", "未知规则层级："+string(layer))
			return
		}
		filtered := make([]Rule, 0, len(rules))
		for _, rule := range rules {
			if rule.Layer == layer {
				filtered = append(filtered, rule)
			}
		}
		rules = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"layers": LayerOrder,
		"rules":  rules,
		"count":  len(rules),
	})
}

func (s *Server) handleRuleDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rule, ok := s.store.RuleByID(id)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "RULE_NOT_FOUND", "未找到规则："+id)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rule": rule})
}

func (s *Server) handleSamples(w http.ResponseWriter, r *http.Request) {
	dataset := s.mock.Dataset()
	writeJSON(w, http.StatusOK, dataset)
}

func (s *Server) handleSampleDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sample, ok := s.mock.Get(id)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "SAMPLE_NOT_FOUND", "未找到本地 mock 样例："+id)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sample": sample})
}

func (s *Server) handleChain(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sample, ok := s.mock.Get(id)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "SAMPLE_NOT_FOUND", "未找到本地 mock 样例："+id)
		return
	}
	evaluation := s.engine.Evaluate(sample.Request, s.store.Rules())
	writeJSON(w, http.StatusOK, map[string]any{
		"source":     "local-mock",
		"sample":     sample,
		"evaluation": evaluation,
	})
}

func (s *Server) handleEvaluate(w http.ResponseWriter, r *http.Request) {
	var input EvaluateRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求体必须是合法 JSON。")
		return
	}
	request := input.Request
	if input.SampleID != "" {
		sample, ok := s.mock.Get(input.SampleID)
		if !ok {
			writeAPIError(w, http.StatusNotFound, "SAMPLE_NOT_FOUND", "未找到本地 mock 样例："+input.SampleID)
			return
		}
		request = sample.Request
	}
	if request.Action == "" {
		writeAPIError(w, http.StatusBadRequest, "ACTION_REQUIRED", "评估请求必须包含 action。")
		return
	}
	evaluation := s.engine.Evaluate(request, s.store.Rules())
	writeJSON(w, http.StatusOK, map[string]any{"evaluation": evaluation})
}

func (s *Server) handleVersions(w http.ResponseWriter, r *http.Request) {
	records := s.store.VersionRecords()
	writeJSON(w, http.StatusOK, map[string]any{
		"records": records,
		"count":   len(records),
	})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	events := s.store.AuditEvents()
	writeJSON(w, http.StatusOK, map[string]any{
		"events": events,
		"count":  len(events),
	})
}

func validLayer(layer Layer) bool {
	for _, info := range LayerOrder {
		if info.Key == layer {
			return true
		}
	}
	return false
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrRuleNotFound):
		writeAPIError(w, http.StatusNotFound, "RULE_NOT_FOUND", err.Error())
	case errors.Is(err, ErrProtectedRule):
		writeAPIError(w, http.StatusForbidden, "PROTECTED_RULE", "平台底线或不可关闭安全规则受保护，不能删除或降级关闭。")
	case errors.Is(err, ErrRuleAlreadyExists):
		writeAPIError(w, http.StatusConflict, "RULE_ALREADY_EXISTS", err.Error())
	case errors.Is(err, ErrUnsupportedLayer):
		writeAPIError(w, http.StatusForbidden, "LAYER_READ_ONLY", "仅租户规则和工作流权限可通过管理员接口变更；平台底线只接受版本化发布。")
	case errors.Is(err, ErrInvalidRuleChange):
		writeAPIError(w, http.StatusBadRequest, "INVALID_RULE_CHANGE", err.Error())
	default:
		writeAPIError(w, http.StatusInternalServerError, "STORE_ERROR", err.Error())
	}
}
