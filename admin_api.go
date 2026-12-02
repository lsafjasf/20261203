package main

import (
	"errors"
	"io"
	"net/http"
)

func adminActor(r *http.Request, bodyActor string) string {
	if bodyActor != "" {
		return bodyActor
	}
	if actor := r.Header.Get("X-Admin-Actor"); actor != "" {
		return actor
	}
	return "admin"
}

func requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if isAdminRequest(r) {
		return true
	}
	writeAPIError(w, http.StatusUnauthorized, "ADMIN_REQUIRED", "请先切换到管理员视图（本地演示使用 admin 角色 Cookie 或 X-Admin-Role: admin）。")
	return false
}

func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	var input CreateRuleRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_RULE", "请求体必须是合法的规则 JSON。")
		return
	}
	input.Actor = adminActor(r, input.Actor)
	rule, record, err := s.store.CreateRule(input.Actor, input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"rule": rule, "version_record": record})
}

func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	id := r.PathValue("id")
	var patch RuleMutation
	if err := decodeJSON(w, r, &patch); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_RULE_CHANGE", "请求体必须是合法的规则变更 JSON。")
		return
	}
	patch.Actor = adminActor(r, patch.Actor)
	rule, record, err := s.store.UpdateRule(id, patch)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rule": rule, "version_record": record})
}

func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rule, ok := s.store.RuleByID(id)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "RULE_NOT_FOUND", "未找到规则："+id)
		return
	}
	if protectedRule(rule) {
		writeAPIError(w, http.StatusForbidden, "BASELINE_RULE_DELETE_FORBIDDEN",
			"管理员可以查看冲突来源，但不能直接删除平台/不可关闭底线规则；规则变更必须记录版本并通过版本发布生效。",
			map[string]any{
				"rule_id":         rule.ID,
				"layer":           rule.Layer,
				"locked":          rule.Locked,
				"non_disableable": rule.NonDisableable,
				"alternative":     "可在版本记录中查看来源；租户/工作流可变规则可删除并追加 delete 版本。",
			})
		return
	}
	if !requireAdmin(w, r) {
		return
	}
	var requestBody struct {
		Actor  string `json:"actor"`
		Reason string `json:"reason"`
	}
	_ = decodeJSON(w, r, &requestBody)
	actor := adminActor(r, requestBody.Actor)
	_, record, err := s.store.DeleteRule(id, actor, requestBody.Reason)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id, "version_record": record})
}

func (s *Server) handleToggleRule(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	id := r.PathValue("id")
	var patch RuleMutation
	if err := decodeJSON(w, r, &patch); err != nil && !errors.Is(err, io.EOF) {
		writeAPIError(w, http.StatusBadRequest, "INVALID_RULE_CHANGE", "请求体必须是合法 JSON。")
		return
	}
	if patch.Enabled == nil {
		current, ok := s.store.RuleByID(id)
		if !ok {
			writeAPIError(w, http.StatusNotFound, "RULE_NOT_FOUND", "未找到规则："+id)
			return
		}
		enabled := !current.Enabled
		patch.Enabled = &enabled
	}
	patch.Actor = adminActor(r, patch.Actor)
	if patch.Reason == "" {
		patch.Reason = "管理员切换规则启用状态"
	}
	rule, record, err := s.store.UpdateRule(id, patch)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rule": rule, "version_record": record})
}
