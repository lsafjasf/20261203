package main

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"time"
)

type leafEval struct {
	node    *TreeNode
	matched map[string]bool
	ids     []string
}

func evaluateTree(tree *TreeNode, records []Record) ([]string, []ConditionStat, error) {
	leaves := map[string]*leafEval{}
	for _, node := range collectConditions(tree) {
		match, err := evaluateCondition(node, records)
		if err != nil {
			return nil, nil, err
		}
		ids := sortedKeys(match)
		leaves[node.ID] = &leafEval{node: node, matched: match, ids: ids}
	}

	matched := evaluateGroup(tree, leaves)
	ids := sortedKeys(matched)
	stats := make([]ConditionStat, 0, len(leaves))
	for _, node := range collectConditions(tree) {
		stats = append(stats, ConditionStat{
			NodeID: node.ID, Matched: len(leaves[node.ID].ids), Status: leafActive,
		})
	}
	return ids, stats, nil
}

func evaluateGroup(node *TreeNode, leaves map[string]*leafEval) map[string]bool {
	if node.Kind == nodeCondition {
		return leaves[node.ID].matched
	}
	result := map[string]bool{}
	if len(node.Children) == 0 {
		return result
	}
	if node.Logic == "OR" {
		for _, child := range node.Children {
			for id := range evaluateGroup(child, leaves) {
				result[id] = true
			}
		}
		return result
	}
	for index, child := range node.Children {
		childSet := evaluateGroup(child, leaves)
		if index == 0 {
			for id := range childSet {
				result[id] = true
			}
			continue
		}
		for id := range result {
			if !childSet[id] {
				delete(result, id)
			}
		}
	}
	return result
}

func evaluateCondition(node *TreeNode, records []Record) (map[string]bool, error) {
	catalog, ok := fieldByKey(node.Field)
	if !ok {
		return nil, fmt.Errorf("未知字段：%s", node.Field)
	}
	result := map[string]bool{}
	for _, record := range records {
		value, ok := recordValue(record, node.Field)
		if !ok {
			continue
		}
		if matchValue(catalog, value, node.Operator, node.Value) {
			result[record.ID] = true
		}
	}
	return result, nil
}

func recordValue(record Record, field string) (any, bool) {
	switch field {
	case "industry":
		return record.Industry, true
	case "region":
		return record.Region, true
	case "employees":
		return record.Employees, true
	case "revenue":
		return record.Revenue, true
	case "health":
		return record.Health, true
	case "lastActiveDays":
		return record.LastActiveDays, true
	case "owner":
		return record.Owner, true
	case "status":
		return record.Status, true
	default:
		return nil, false
	}
}

func matchValue(field FieldDef, actual any, operator string, expected any) bool {
	if field.Type == "number" {
		left, okLeft := toFloat(actual)
		right, okRight := toFloat(expected)
		if !okLeft || !okRight {
			return false
		}
		switch operator {
		case "eq":
			return math.Abs(left-right) < 0.000001
		case "gt":
			return left > right
		case "gte":
			return left >= right
		case "lt":
			return left < right
		case "lte":
			return left <= right
		}
		return false
	}

	left, ok := actual.(string)
	if !ok {
		return false
	}
	switch operator {
	case "eq":
		right, _ := expected.(string)
		return left == right
	case "neq":
		right, _ := expected.(string)
		return left != right
	case "in":
		values, err := toStrings(expected)
		return err == nil && slices.Contains(values, left)
	default:
		return false
	}
}

func collectConditions(node *TreeNode) []*TreeNode {
	if node == nil {
		return nil
	}
	if node.Kind == nodeCondition {
		return []*TreeNode{node}
	}
	result := []*TreeNode{}
	for _, child := range node.Children {
		result = append(result, collectConditions(child)...)
	}
	return result
}

func sortedKeys(values map[string]bool) []string {
	result := make([]string, 0, len(values))
	for key := range values {
		result = append(result, key)
	}
	sort.Strings(result)
	return result
}

func makeEstimate(total, matched int, stats []ConditionStat, revision int) ScopeEstimate {
	percent := 0.0
	if total > 0 {
		percent = math.Round(float64(matched)/float64(total)*1000) / 10
	}
	return ScopeEstimate{
		Total: total, Matched: matched, Percent: percent,
		ConditionStats: stats, SourceRevision: revision, ComputedAt: time.Now().UTC(),
	}
}

func cloneTree(tree *TreeNode) *TreeNode {
	if tree == nil {
		return nil
	}
	clone := *tree
	clone.Children = make([]*TreeNode, len(tree.Children))
	for i, child := range tree.Children {
		clone.Children[i] = cloneTree(child)
	}
	return &clone
}
