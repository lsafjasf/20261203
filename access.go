package main

import (
	"sort"
	"strings"
)

var allAccessFields = []FieldDefinition{
	{Path: "trace.name", Label: "链路名称", Group: "链路"},
	{Path: "trace.status", Label: "链路状态", Group: "链路"},
	{Path: "trace.model", Label: "主模型", Group: "链路"},
	{Path: "trace.started_at", Label: "开始时间", Group: "链路"},
	{Path: "trace.duration_ms", Label: "链路耗时", Group: "链路"},
	{Path: "trace.environment", Label: "运行环境", Group: "链路"},
	{Path: "trace.span_count", Label: "Span 数量", Group: "链路"},
	{Path: "trace.failed_spans", Label: "失败 Span 数", Group: "链路"},
	{Path: "span.name", Label: "Span 名称", Group: "Span"},
	{Path: "span.kind", Label: "Span 类型", Group: "Span"},
	{Path: "span.status", Label: "Span 状态", Group: "Span"},
	{Path: "span.started_at", Label: "开始时间", Group: "Span"},
	{Path: "span.duration_ms", Label: "Span 耗时", Group: "Span"},
	{Path: "span.model", Label: "模型", Group: "Span"},
	{Path: "span.prompt", Label: "提示词", Group: "Span"},
	{Path: "span.output", Label: "模型输出", Group: "Span"},
	{Path: "span.error", Label: "异常信息", Group: "Span"},
	{Path: "span.tokens", Label: "Token 用量", Group: "Span"},
	{Path: "span.tool", Label: "工具调用", Group: "Span"},
	{Path: "span.attributes", Label: "扩展属性", Group: "Span"},
}

func defaultInvestigatorFields() []string {
	return []string{
		"trace.name",
		"trace.status",
		"trace.model",
		"trace.started_at",
		"trace.duration_ms",
		"trace.environment",
		"trace.span_count",
		"trace.failed_spans",
		"span.name",
		"span.kind",
		"span.status",
		"span.started_at",
		"span.duration_ms",
		"span.model",
		"span.prompt",
		"span.output",
		"span.error",
		"span.tokens",
		"span.tool",
	}
}

func knownAccessFields() map[string]FieldDefinition {
	out := make(map[string]FieldDefinition, len(allAccessFields))
	for _, field := range allAccessFields {
		out[field.Path] = field
	}
	return out
}

func validateAccessFields(fields []string) ([]string, error) {
	known := knownAccessFields()
	seen := make(map[string]struct{}, len(fields))
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		if _, ok := known[field]; !ok {
			return nil, &ConfigError{Message: "未知字段：" + field}
		}
		if _, duplicate := seen[field]; duplicate {
			continue
		}
		seen[field] = struct{}{}
		out = append(out, field)
	}
	sort.Strings(out)
	return out, nil
}

func allowedSet(fields []string) map[string]bool {
	out := make(map[string]bool, len(fields))
	for _, field := range fields {
		out[field] = true
	}
	return out
}

func filterTrace(trace Trace, allowed map[string]bool, admin bool) map[string]any {
	can := func(field string) bool {
		return admin || allowed[field]
	}
	out := map[string]any{"id": trace.ID}
	if can("trace.name") {
		out["name"] = trace.Name
	}
	if can("trace.status") {
		out["status"] = trace.Status
	}
	if can("trace.model") {
		out["model"] = trace.Model
	}
	if can("trace.started_at") {
		out["started_at"] = trace.StartedAt
	}
	if can("trace.duration_ms") {
		out["duration_ms"] = trace.DurationMS
	}
	if can("trace.environment") {
		out["environment"] = trace.Environment
	}
	if can("trace.span_count") {
		out["span_count"] = len(trace.Spans)
	}
	if can("trace.failed_spans") {
		failures := 0
		for _, span := range trace.Spans {
			if span.Status == "failed" {
				failures++
			}
		}
		out["failed_spans"] = failures
	}

	spans := make([]map[string]any, 0, len(trace.Spans))
	for _, span := range trace.Spans {
		item := map[string]any{
			"id":       span.ID,
			"trace_id": span.TraceID,
		}
		if span.ParentID != "" {
			item["parent_id"] = span.ParentID
		}
		if can("span.name") {
			item["name"] = span.Name
		}
		if can("span.kind") {
			item["kind"] = span.Kind
		}
		if can("span.status") {
			item["status"] = span.Status
		}
		if can("span.started_at") {
			item["started_at"] = span.StartedAt
		}
		if can("span.duration_ms") {
			item["duration_ms"] = span.DurationMS
		}
		if can("span.model") {
			item["model"] = span.Model
		}
		if can("span.prompt") {
			item["prompt"] = span.Prompt
		}
		if can("span.output") {
			item["output"] = span.Output
		}
		if can("span.error") {
			item["error"] = span.Error
		}
		if can("span.tokens") {
			item["tokens"] = span.Tokens
		}
		if can("span.tool") && span.Tool != nil {
			item["tool"] = span.Tool
		}
		if can("span.attributes") && span.Attributes != nil {
			item["attributes"] = span.Attributes
		}
		spans = append(spans, item)
	}
	out["spans"] = spans
	return out
}

func filterFailedSpan(record FailedSpanRecord, allowed map[string]bool, admin bool) map[string]any {
	can := func(field string) bool {
		return admin || allowed[field]
	}
	out := map[string]any{
		"trace_id": record.TraceID,
		"span_id":  record.SpanID,
	}
	if can("trace.name") {
		out["trace_name"] = record.TraceName
	}
	if can("span.name") {
		out["span_name"] = record.SpanName
	}
	if can("span.kind") {
		out["kind"] = record.Kind
	}
	if can("span.model") {
		out["model"] = record.Model
	}
	if can("span.status") {
		out["status"] = record.Status
	}
	if can("span.error") {
		out["error"] = record.Error
	}
	if can("span.prompt") {
		out["prompt"] = record.Prompt
	}
	if can("span.started_at") {
		out["started_at"] = record.StartedAt
	}
	if can("span.duration_ms") {
		out["duration_ms"] = record.DurationMS
	}
	return out
}
