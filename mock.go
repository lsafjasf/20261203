package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var redactionTokenPattern = regexp.MustCompile(`\[REDACTED:[a-z_]+:[0-9a-f]{12}\]`)

type anomalyRequest struct {
	TraceID string `json:"trace_id"`
	SpanID  string `json:"span_id"`
}

type anomalyResponse struct {
	Source          string           `json:"source"`
	Headline        string           `json:"headline"`
	Summary         string           `json:"summary"`
	RootCause       string           `json:"root_cause"`
	Impact          string           `json:"impact"`
	Recommendations []string         `json:"recommendations"`
	Evidence        []map[string]any `json:"evidence"`
	Confidence      float64          `json:"confidence"`
	GeneratedAt     time.Time        `json:"generated_at"`
}

func (s *Server) handleMockAnomaly(w http.ResponseWriter, r *http.Request) {
	info, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	var body anomalyRequest
	if err := decodeJSON(r, &body, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "异常摘要请求格式不正确")
		return
	}
	trace, found := s.store.GetTrace(strings.TrimSpace(body.TraceID))
	if !found {
		writeError(w, http.StatusNotFound, "trace_not_found", "未找到该调用链")
		return
	}
	allowed := allowedSet(s.fieldsFor(info))
	summary := buildMockAnomaly(trace, body.SpanID, allowed, info.Role == RoleAdmin)
	writeJSON(w, http.StatusOK, summary)
}

func buildMockAnomaly(trace Trace, spanID string, allowed map[string]bool, admin bool) anomalyResponse {
	can := func(field string) bool { return admin || allowed[field] }
	span := chooseAnomalySpan(trace, spanID)
	category, headline, rootCause, confidence := classifyAnomaly(span, can("span.error"))

	summaryParts := []string{fmt.Sprintf("本地 mock 分析了调用链「%s」", safeTraceLabel(trace, can("trace.name")))}
	if can("trace.model") && trace.Model != "" {
		summaryParts = append(summaryParts, "主模型为 "+trace.Model)
	}
	if can("trace.duration_ms") {
		summaryParts = append(summaryParts, fmt.Sprintf("总耗时 %d ms", trace.DurationMS))
	}
	summaryParts = append(summaryParts, "定位到 "+category+"。")

	evidence := make([]map[string]any, 0, 4)
	if span.ID != "" {
		evidence = append(evidence, map[string]any{"field": "span.id", "value": span.ID})
	}
	if can("span.name") && span.Name != "" {
		evidence = append(evidence, map[string]any{"field": "span.name", "value": span.Name})
	}
	if can("span.kind") && span.Kind != "" {
		evidence = append(evidence, map[string]any{"field": "span.kind", "value": span.Kind})
	}
	if can("span.status") && span.Status != "" {
		evidence = append(evidence, map[string]any{"field": "span.status", "value": span.Status})
	}
	if can("span.error") && span.Error != "" {
		evidence = append(evidence, map[string]any{"field": "span.error", "value": truncateRunes(span.Error, 180)})
	}
	if can("span.prompt") && span.Prompt != "" {
		evidence = append(evidence, map[string]any{"field": "span.prompt", "value": truncateRunes(span.Prompt, 160)})
	}

	impact := "该异常影响了当前模型调用链的完整交付。"
	if can("trace.status") && trace.Status == "failed" {
		impact = "链路以失败状态结束，用户请求可能未获得完整响应。"
	}

	return anomalyResponse{
		Source:          "local-mock",
		Headline:        headline,
		Summary:         strings.Join(summaryParts, "，"),
		RootCause:       rootCause,
		Impact:          impact,
		Recommendations: anomalyRecommendations(category),
		Evidence:        evidence,
		Confidence:      confidence,
		GeneratedAt:     nowUTC(),
	}
}

func chooseAnomalySpan(trace Trace, requested string) Span {
	if requested != "" {
		for _, span := range trace.Spans {
			if span.ID == requested {
				return span
			}
		}
	}
	for _, span := range trace.Spans {
		if span.Status == "failed" {
			return span
		}
	}
	if len(trace.Spans) > 0 {
		return trace.Spans[len(trace.Spans)-1]
	}
	return Span{}
}

func classifyAnomaly(span Span, canReadError bool) (string, string, string, float64) {
	errorText := ""
	if canReadError {
		errorText = strings.ToLower(span.Error)
	}
	switch {
	case strings.Contains(errorText, "timeout") || strings.Contains(errorText, "deadline"):
		return "上游超时",
			"模型上游在限定时间内未返回",
			"上游推理服务响应超时，重试未能在链路截止时间内完成。",
			0.91
	case strings.Contains(errorText, "credential") || strings.Contains(errorText, "401") || strings.Contains(errorText, "invalid_token"):
		return "工具凭证失效",
			"工具调用因凭证失效中断",
			"下游工具凭证已过期或被撤销，鉴权网关返回 401。",
			0.94
	case strings.Contains(errorText, "validation") || strings.Contains(errorText, "schema"):
		return "输出校验失败",
			"模型输出未通过结构校验",
			"模型返回内容缺少约定字段，严格 JSON 守卫拒绝了本次输出。",
			0.88
	case strings.Contains(errorText, "rate") || strings.Contains(errorText, "429"):
		return "上游限流",
			"上游配额触发限流",
			"模型供应商返回配额或速率限制，当前重试策略不足以恢复。",
			0.89
	case span.Status == "failed":
		return "调用链异常",
			"调用链存在失败 Span",
			"失败 Span 未匹配到已知异常模板，建议结合脱敏关联哈希继续排查。",
			0.72
	default:
		return "延迟偏高",
			"调用链延迟需要关注",
			"当前链路状态正常，但结合耗时分布仍建议检查上游 P95 延迟。",
			0.64
	}
}

func anomalyRecommendations(category string) []string {
	switch category {
	case "工具凭证失效":
		return []string{
			"轮换下游工具凭证，并检查密钥的过期时间与作用域。",
			"对 401 响应启用一次无感刷新后重试，避免直接终结链路。",
			"使用关联哈希检索同一凭证在其它 Span 中的失败记录。",
		}
	case "上游超时":
		return []string{
			"检查模型供应商 P95 延迟与当前区域网络状况。",
			"缩短单次调用超时并增加指数退避，避免占满链路时间预算。",
			"将重试 Span 与首个失败 Span 通过 Trace ID 关联展示。",
		}
	case "输出校验失败":
		return []string{
			"复核结构化输出 schema，确认必填字段与模型响应一致。",
			"在严格校验前增加一次轻量修复重试。",
			"保留掩码后的原始输出摘要用于回归测试。",
		}
	case "上游限流":
		return []string{
			"检查供应商配额与当前租户速率限制。",
			"启用排队与退避策略，避免瞬时并发重试。",
			"对限流 Span 增加供应商响应头审计字段。",
		}
	default:
		return []string{
			"展开失败 Span 查看脱敏后的提示词与工具参数。",
			"通过哈希关联检查相同值是否在其它链路中重复出现。",
			"补充该异常类别的本地 mock 分类规则。",
		}
	}
}

func safeTraceLabel(trace Trace, canReadName bool) string {
	if canReadName && trace.Name != "" {
		return trace.Name
	}
	return trace.ID
}

type maskFinding struct {
	TraceID string `json:"trace_id"`
	SpanID  string `json:"span_id,omitempty"`
	Field   string `json:"field"`
	Rule    string `json:"rule"`
}

type validationResponse struct {
	Source        string        `json:"source"`
	Passed        bool          `json:"passed"`
	CheckedSpans  int           `json:"checked_spans"`
	CheckedFields int           `json:"checked_fields"`
	Correlations  int           `json:"correlations"`
	Findings      []maskFinding `json:"findings"`
	ValidatedAt   time.Time     `json:"validated_at"`
}

func (s *Server) handleMockValidate(w http.ResponseWriter, r *http.Request) {
	info, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	var body struct {
		TraceID string `json:"trace_id"`
	}
	if r.ContentLength > 0 {
		if err := decodeJSON(r, &body, 64*1024); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request", "脱敏校验请求格式不正确")
			return
		}
	}
	allowed := allowedSet(s.fieldsFor(info))
	traces := s.store.Traces()
	if strings.TrimSpace(body.TraceID) != "" {
		trace, found := s.store.GetTrace(strings.TrimSpace(body.TraceID))
		if !found {
			writeError(w, http.StatusNotFound, "trace_not_found", "未找到该调用链")
			return
		}
		traces = []Trace{trace}
	}
	result := validateMaskedTraces(traces, allowed, info.Role == RoleAdmin)
	result.Correlations = len(s.store.Correlations())
	writeJSON(w, http.StatusOK, result)
}

func validateMaskedTraces(traces []Trace, allowed map[string]bool, admin bool) validationResponse {
	detectors, _ := defaultMaskRules()
	checkedFields := 0
	checkedSpans := 0
	findings := make([]maskFinding, 0)
	seen := make(map[string]struct{})

	addFindings := func(traceID, spanID, field, value string) {
		if !admin && !correlationFieldAllowed(field, allowed) {
			return
		}
		value = redactionTokenPattern.ReplaceAllString(value, "")
		for _, detector := range detectors {
			if detector.re == nil || !detector.re.MatchString(value) {
				continue
			}
			key := traceID + "|" + spanID + "|" + field + "|" + detector.Name
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			findings = append(findings, maskFinding{
				TraceID: traceID,
				SpanID:  spanID,
				Field:   field,
				Rule:    detector.Name,
			})
		}
	}

	for _, trace := range traces {
		checkedSpans += len(trace.Spans)
		if admin || allowed["trace.name"] {
			checkedFields++
			addFindings(trace.ID, "", "trace.name", trace.Name)
		}
		for _, span := range trace.Spans {
			if admin || allowed["span.prompt"] {
				checkedFields++
				addFindings(trace.ID, span.ID, "span.prompt", span.Prompt)
			}
			if admin || allowed["span.output"] {
				checkedFields++
				addFindings(trace.ID, span.ID, "span.output", span.Output)
			}
			if admin || allowed["span.error"] {
				checkedFields++
				addFindings(trace.ID, span.ID, "span.error", span.Error)
			}
			if span.Tool != nil && (admin || allowed["span.tool"]) {
				checkedFields++
				scanMaskedValue(span.Tool.Arguments, "span.tool.arguments", func(path, value string) {
					addFindings(trace.ID, span.ID, path, value)
				})
			}
			if span.Attributes != nil && (admin || allowed["span.attributes"]) {
				checkedFields++
				scanMaskedValue(span.Attributes, "span.attributes", func(path, value string) {
					addFindings(trace.ID, span.ID, path, value)
				})
			}
		}
	}
	return validationResponse{
		Source:        "local-mock",
		Passed:        len(findings) == 0,
		CheckedSpans:  checkedSpans,
		CheckedFields: checkedFields,
		Findings:      findings,
		ValidatedAt:   nowUTC(),
	}
}

func scanMaskedValue(value any, path string, report func(path, value string)) {
	switch typed := value.(type) {
	case string:
		report(path, typed)
	case map[string]any:
		for key, item := range typed {
			scanMaskedValue(item, path+"."+key, report)
		}
	case []any:
		for i, item := range typed {
			scanMaskedValue(item, fmt.Sprintf("%s[%d]", path, i), report)
		}
	}
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
