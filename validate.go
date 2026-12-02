package main

import (
	"encoding/json"
	"fmt"
	"sort"
)

// validateExample 对照 Schema 逐字段校验示例与响应结构。
func validateExample(ex *Example, schema *SchemaVersion) []FieldError {
	var errs []FieldError

	var body map[string]any
	if err := json.Unmarshal([]byte(ex.Body), &body); err != nil {
		return []FieldError{{Field: "$", Message: "示例不是合法 JSON 对象: " + err.Error()}}
	}

	if ex.Kind == "response" {
		ok := false
		for _, sc := range schema.StatusCodes {
			if sc.Code == ex.StatusCode {
				ok = true
				break
			}
		}
		if !ok {
			errs = append(errs, FieldError{
				Field:   "$status",
				Message: fmt.Sprintf("状态码 %d 未在 Schema v%d 中定义", ex.StatusCode, schema.Version),
			})
		}
	}

	known := map[string]Field{}
	for _, f := range schema.Fields {
		known[f.Name] = f
		if f.Required {
			if _, present := body[f.Name]; !present {
				errs = append(errs, FieldError{
					Field:   f.Name,
					Message: "缺少必填字段",
				})
			}
		}
	}

	keys := make([]string, 0, len(body))
	for k := range body {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		f, ok := known[k]
		if !ok {
			errs = append(errs, FieldError{
				Field:   k,
				Message: fmt.Sprintf("字段在 Schema v%d 中不存在", schema.Version),
			})
			continue
		}
		if msg := checkType(k, body[k], f.Type); msg != "" {
			errs = append(errs, FieldError{Field: k, Message: msg})
		}
	}
	return errs
}

func checkType(name string, v any, want string) string {
	switch want {
	case "string":
		if _, ok := v.(string); !ok {
			return fmt.Sprintf("期望 string，实际 %s", jsonType(v))
		}
	case "integer":
		n, ok := v.(float64)
		if !ok || n != float64(int64(n)) {
			return fmt.Sprintf("期望 integer，实际 %s", jsonType(v))
		}
	case "number":
		if _, ok := v.(float64); !ok {
			return fmt.Sprintf("期望 number，实际 %s", jsonType(v))
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return fmt.Sprintf("期望 boolean，实际 %s", jsonType(v))
		}
	case "object":
		if _, ok := v.(map[string]any); !ok {
			return fmt.Sprintf("期望 object，实际 %s", jsonType(v))
		}
	case "array":
		if _, ok := v.([]any); !ok {
			return fmt.Sprintf("期望 array，实际 %s", jsonType(v))
		}
	}
	return ""
}

func jsonType(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "boolean"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	default:
		return "unknown"
	}
}

// markStaleExamples 在字段删除或状态码变化后，只标出失效示例。
// 返回被新标记为失效的示例 ID。
func markStaleExamples(s *Store, routeID string, schema *SchemaVersion) []string {
	var marked []string
	for i := range s.Examples {
		ex := &s.Examples[i]
		if ex.RouteID != routeID || ex.Stale {
			continue
		}
		if errs := validateExample(ex, schema); len(errs) > 0 {
			ex.Stale = true
			ex.Valid = false
			ex.InvalidReason = errs[0].Field + ": " + errs[0].Message
			marked = append(marked, ex.ID)
		}
	}
	return marked
}
