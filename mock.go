package main

import (
	"fmt"
	"strings"
)

// mockFieldHints 是本地 mock 的字段说明库，不依赖任何外部服务。
var mockFieldHints = map[string]string{
	"id":         "资源唯一标识，由服务端生成",
	"name":       "显示名称，长度建议 1-64 字符",
	"email":      "邮箱地址，需符合 RFC 5322 格式",
	"age":        "年龄，非负整数",
	"created_at": "创建时间，RFC 3339 格式",
	"updated_at": "最近更新时间，RFC 3339 格式",
	"status":     "业务状态，取值见错误码表",
	"page":       "分页页码，从 1 开始",
	"page_size":  "每页条数，建议不超过 100",
	"tags":       "标签列表，用于筛选",
}

// mockDescribe 为字段生成参数说明。
func mockDescribe(f Field) string {
	if hint, ok := mockFieldHints[strings.ToLower(f.Name)]; ok {
		return hint
	}
	switch f.Type {
	case "string":
		return fmt.Sprintf("%s 字符串参数", f.Name)
	case "integer":
		return fmt.Sprintf("%s 整型参数", f.Name)
	case "number":
		return fmt.Sprintf("%s 数值参数", f.Name)
	case "boolean":
		return fmt.Sprintf("%s 布尔开关", f.Name)
	case "array":
		return fmt.Sprintf("%s 列表参数", f.Name)
	case "object":
		return fmt.Sprintf("%s 对象参数", f.Name)
	}
	return f.Name + " 参数"
}

// mockSuggest 为字段给出修改建议（本地 mock）。
func mockSuggest(f Field) []string {
	var out []string
	if strings.Contains(f.Name, "-") || strings.Contains(f.Name, " ") {
		out = append(out, "字段名建议使用 snake_case，避免连字符或空格")
	}
	if f.Type == "integer" && strings.Contains(strings.ToLower(f.Name), "id") {
		out = append(out, "ID 类字段建议改用 string，避免 64 位整型精度丢失")
	}
	if f.Required && f.Description == "" {
		out = append(out, "必填字段建议补充说明，便于调用方理解约束")
	}
	if f.Type == "string" && strings.HasSuffix(strings.ToLower(f.Name), "_at") {
		out = append(out, "时间字段建议统一使用 RFC 3339 格式")
	}
	if len(out) == 0 {
		out = append(out, "暂无修改建议")
	}
	return out
}
