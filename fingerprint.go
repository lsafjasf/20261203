package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

func conditionHash(tree *TreeNode) string {
	signature := semanticSignature(tree)
	sum := sha256.Sum256([]byte(signature))
	return hex.EncodeToString(sum[:])
}

func semanticSignature(node *TreeNode) string {
	if node == nil {
		return "nil"
	}
	if node.Kind == nodeCondition {
		value := semanticValue(node.Value)
		return fmt.Sprintf("c:%s:%s:%s", node.Field, node.Operator, value)
	}
	children := make([]string, 0, len(node.Children))
	for _, child := range node.Children {
		children = append(children, semanticSignature(child))
	}
	slices.Sort(children)
	return fmt.Sprintf("g:%s:[%s]", strings.ToUpper(node.Logic), strings.Join(children, "|"))
}

func semanticValue(value any) string {
	switch typed := value.(type) {
	case []string:
		values := slices.Clone(typed)
		slices.Sort(values)
		raw, _ := json.Marshal(values)
		return string(raw)
	case []any:
		values := make([]string, 0, len(typed))
		for _, item := range typed {
			values = append(values, fmt.Sprint(item))
		}
		slices.Sort(values)
		raw, _ := json.Marshal(values)
		return string(raw)
	default:
		raw, _ := json.Marshal(value)
		return string(raw)
	}
}
