package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
)

type treeWalk struct {
	conditions int
	leaves     []*TreeNode
}

func validateTree(tree *TreeNode, state RuntimeState) ([]ValidationIssue, []*TreeNode) {
	issues := []ValidationIssue{}
	if tree == nil {
		return append(issues, issue("", "", "tree_required", "条件树不能为空")), nil
	}

	seen := map[string]bool{}
	walk := &treeWalk{}
	var visit func(*TreeNode, int)
	visit = func(node *TreeNode, depth int) {
		if node == nil {
			issues = append(issues, issue("", "", "node_required", "条件节点不能为空"))
			return
		}
		if depth > 5 {
			issues = append(issues, issue(node.ID, "", "depth_exceeded", "条件树最多支持 5 层"))
			return
		}
		if strings.TrimSpace(node.ID) == "" {
			issues = append(issues, issue("", "", "node_id_required", "每个条件节点都需要 ID"))
		} else if seen[node.ID] {
			issues = append(issues, issue(node.ID, "", "duplicate_node_id", "条件节点 ID 不能重复"))
		}
		seen[node.ID] = true

		switch node.Kind {
		case nodeGroup:
			validateGroup(node, depth, issues, visit)
		case nodeCondition:
			walk.conditions++
			walk.leaves = append(walk.leaves, node)
			issues = append(issues, validateCondition(node, state)...)
		default:
			issues = append(issues, issue(node.ID, "", "invalid_node_kind", "节点类型必须为 group 或 condition"))
		}
	}
	visit(tree, 1)

	if walk.conditions == 0 {
		issues = append(issues, issue(tree.ID, "", "condition_required", "至少需要一个筛选条件"))
	}
	if walk.conditions > 24 {
		issues = append(issues, issue(tree.ID, "", "too_many_conditions", "单个筛选最多包含 24 个条件"))
	}
	return dedupeIssues(issues), walk.leaves
}

func validateGroup(node *TreeNode, depth int, issues []ValidationIssue, visit func(*TreeNode, int)) {
	node.Logic = strings.ToUpper(strings.TrimSpace(node.Logic))
	if node.Logic != "AND" && node.Logic != "OR" {
		issues = append(issues, issue(node.ID, "", "invalid_logic", "条件组逻辑必须为 AND 或 OR"))
	}
	if len(node.Children) == 0 {
		issues = append(issues, issue(node.ID, "", "empty_group", "条件组至少需要一个子条件"))
		return
	}
	for _, child := range node.Children {
		visit(child, depth+1)
	}
}

func validateCondition(node *TreeNode, state RuntimeState) []ValidationIssue {
	field, ok := fieldByKey(node.Field)
	if !ok {
		return []ValidationIssue{issue(node.ID, node.Field, "unknown_field", "字段不存在或已下线")}
	}
	if !slices.Contains(field.Operators, node.Operator) {
		return []ValidationIssue{issue(node.ID, node.Field, "invalid_operator",
			fmt.Sprintf("%s 不支持当前算子", field.Label))}
	}
	if !permissionAllowed(state, field.Permission) {
		return []ValidationIssue{issue(node.ID, node.Field, "permission_denied",
			fmt.Sprintf("当前账号没有「%s」字段的读取权限", field.Label))}
	}

	normalized, err := normalizeValue(field, node.Operator, node.Value)
	if err != nil {
		return []ValidationIssue{issue(node.ID, node.Field, "invalid_value", err.Error())}
	}
	node.Value = normalized
	return nil
}

func normalizeValue(field FieldDef, operator string, raw any) (any, error) {
	if raw == nil {
		return nil, fmt.Errorf("「%s」缺少筛选值", field.Label)
	}
	switch field.Type {
	case "number":
		value, ok := toFloat(raw)
		if !ok || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, fmt.Errorf("「%s」需要填写有效数字", field.Label)
		}
		if field.Key == "health" && (value < 0 || value > 100) {
			return nil, fmt.Errorf("账户健康度需在 0 到 100 之间")
		}
		if value < 0 {
			return nil, fmt.Errorf("「%s」不能为负数", field.Label)
		}
		return value, nil
	case "enum":
		if operator == "in" {
			values, err := toStrings(raw)
			if err != nil || len(values) == 0 {
				return nil, fmt.Errorf("「%s」请至少选择一个值", field.Label)
			}
			for _, value := range values {
				if !slices.Contains(field.Options, value) {
					return nil, fmt.Errorf("「%s」不是 %s 的有效选项", value, field.Label)
				}
			}
			return values, nil
		}
		value, ok := raw.(string)
		if !ok || strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("「%s」请选择一个值", field.Label)
		}
		value = strings.TrimSpace(value)
		if !slices.Contains(field.Options, value) {
			return nil, fmt.Errorf("「%s」不是 %s 的有效选项", value, field.Label)
		}
		return value, nil
	default:
		return nil, fmt.Errorf("暂不支持字段类型 %s", field.Type)
	}
}

func toFloat(value any) (float64, bool) {
	switch n := value.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		v, err := n.Float64()
		return v, err == nil
	case string:
		var v float64
		_, err := fmt.Sscan(strings.TrimSpace(n), &v)
		return v, err == nil
	default:
		return 0, false
	}
}

func toStrings(value any) ([]string, error) {
	raw, ok := value.([]any)
	if ok {
		result := make([]string, 0, len(raw))
		for _, item := range raw {
			text, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("选项值必须为文本")
			}
			result = append(result, strings.TrimSpace(text))
		}
		return result, nil
	}
	switch values := value.(type) {
	case []string:
		return values, nil
	case string:
		if strings.TrimSpace(values) == "" {
			return nil, fmt.Errorf("选项值不能为空")
		}
		return []string{strings.TrimSpace(values)}, nil
	default:
		return nil, fmt.Errorf("选项值必须为数组")
	}
}

func issue(nodeID, field, code, message string) ValidationIssue {
	return ValidationIssue{
		NodeID: nodeID, Field: field, Code: code, Severity: "error", Message: message,
	}
}

func dedupeIssues(input []ValidationIssue) []ValidationIssue {
	seen := map[string]bool{}
	result := make([]ValidationIssue, 0, len(input))
	for _, item := range input {
		key := item.NodeID + "|" + item.Code
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, item)
	}
	return result
}

func permissionAllowed(state RuntimeState, permission string) bool {
	if slices.Contains(state.RevokedPermissions, permission) {
		return false
	}
	return slices.Contains(viewer.Permissions, permission)
}

func effectiveViewer(state RuntimeState) Viewer {
	if len(state.RevokedPermissions) == 0 {
		return viewer
	}
	result := viewer
	result.Permissions = slices.DeleteFunc(slices.Clone(viewer.Permissions),
		func(permission string) bool { return slices.Contains(state.RevokedPermissions, permission) })
	return result
}

func permittedFields(state RuntimeState) []FieldDef {
	result := make([]FieldDef, 0, len(fieldCatalog))
	for _, field := range fieldCatalog {
		if permissionAllowed(state, field.Permission) {
			result = append(result, field)
		}
	}
	return result
}
