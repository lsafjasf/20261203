package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testMasker(t *testing.T) *Masker {
	t.Helper()
	t.Setenv("MASK_POLICY_FILE", "")
	t.Setenv("MASK_HASH_KEY", "unit-test-hash-key")
	masker, err := NewMaskerFromEnv()
	if err != nil {
		t.Fatalf("NewMaskerFromEnv: %v", err)
	}
	return masker
}

func sensitiveTrace() Trace {
	now := time.Now().UTC()
	return Trace{
		ID:          "trc_test_mask",
		Name:        "客户：林雨",
		Status:      "failed",
		StartedAt:   now,
		DurationMS:  100,
		Model:       "gpt-test",
		Environment: "test",
		Spans: []Span{
			{
				ID:        "spn_test_1",
				TraceID:   "trc_test_mask",
				Name:      "tool.customer_lookup",
				Kind:      "tool",
				Status:    "failed",
				StartedAt: now,
				Prompt:    "客户：姓名：林雨，邮箱 lin.yu@example.com，电话 13800138000，密钥 sk-demo1234567890abcdef。",
				Output:    "lookup failed for lin.yu@example.com",
				Error:     "401 invalid_token",
				Tool: &ToolCall{
					Name: "crm.lookup",
					Arguments: map[string]any{
						"email": "lin.yu@example.com",
						"tool_credentials": map[string]any{
							"client_secret": "super-secret-value",
							"client_id":     "client-1",
						},
					},
				},
				Attributes: map[string]any{
					"http.status_code": 401,
					"retry.count":      2,
					"owner":            "林雨",
				},
			},
			{
				ID:        "spn_test_2",
				TraceID:   "trc_test_mask",
				Name:      "agent.reply",
				Kind:      "llm",
				Status:    "ok",
				StartedAt: now,
				Prompt:    "通知 lin.yu@example.com 查询失败。",
			},
		},
	}
}

func TestMaskerRedactsSensitiveValuesAndKeepsCorrelation(t *testing.T) {
	masker := testMasker(t)
	trace := sensitiveTrace()
	correlations, err := masker.MaskTrace(&trace)
	if err != nil {
		t.Fatalf("MaskTrace: %v", err)
	}
	encoded, err := json.Marshal(trace)
	if err != nil {
		t.Fatalf("marshal masked trace: %v", err)
	}
	text := string(encoded)
	for _, raw := range []string{
		"lin.yu@example.com",
		"13800138000",
		"sk-demo1234567890abcdef",
		"super-secret-value",
		"林雨",
	} {
		if strings.Contains(text, raw) {
			t.Fatalf("masked trace still contains raw value %q: %s", raw, text)
		}
	}
	if !strings.Contains(trace.Spans[0].Prompt, "[REDACTED:personal_data:") {
		t.Fatalf("prompt was not masked: %s", trace.Spans[0].Prompt)
	}
	if !strings.Contains(trace.Spans[0].Prompt, "[REDACTED:api_key:") {
		t.Fatalf("api key was not classified as api_key: %s", trace.Spans[0].Prompt)
	}
	auth := trace.Spans[0].Tool.Arguments["tool_credentials"].(map[string]any)
	for key, value := range auth {
		token, ok := value.(string)
		if !ok || !strings.HasPrefix(token, "[REDACTED:tool_credential:") {
			t.Fatalf("tool credential %s was not masked: %#v", key, value)
		}
	}

	emailToken := maskedToken("personal_data", masker.hash("lin.yu@example.com"))
	for _, span := range trace.Spans {
		if span.Prompt != "" && !strings.Contains(span.Prompt, emailToken) {
			t.Fatalf("email correlation token missing from prompt: %s", span.Prompt)
		}
	}
	emailHash := masker.hash("lin.yu@example.com")
	emailCorrelations := 0
	for _, correlation := range correlations {
		if correlation.Hash == emailHash && correlation.SpanID != "" {
			emailCorrelations++
		}
		if correlation.TraceID != trace.ID {
			t.Fatalf("correlation trace id = %q, want %q", correlation.TraceID, trace.ID)
		}
	}
	if emailCorrelations < 2 {
		t.Fatalf("email should be correlated across spans, got %d records", emailCorrelations)
	}
	seenTraces := map[string]bool{}
	for _, correlation := range correlations {
		if strings.Contains(correlation.Hash, "lin.yu") || strings.Contains(correlation.Token, "lin.yu") {
			t.Fatal("correlation contains raw data")
		}
		if len(correlation.Hash) != 64 {
			t.Fatalf("hash length = %d, want 64", len(correlation.Hash))
		}
		seenTraces[correlation.TraceID] = true
	}
	if !seenTraces[trace.ID] {
		t.Fatal("correlations are missing trace id")
	}
}

func TestMaskerConfigurationFailureIsExplicit(t *testing.T) {
	dir := t.TempDir()
	policyPath := filepath.Join(dir, "bad-policy.json")
	if err := os.WriteFile(policyPath, []byte(`{"extra_rules":[{"name":"broken","kind":"api_key","pattern":"["}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MASK_POLICY_FILE", policyPath)
	masker, err := NewMaskerFromEnv()
	if err == nil {
		t.Fatal("expected configuration error")
	}
	if masker.Ready() {
		t.Fatal("masker must not be ready after invalid policy")
	}
	if _, err := masker.MaskTrace(&Trace{}); !errors.Is(err, ErrMaskingUnavailable) {
		t.Fatalf("MaskTrace error = %v, want ErrMaskingUnavailable", err)
	}
}

func TestFieldFilterRemovesUnauthorizedContent(t *testing.T) {
	trace := sensitiveTrace()
	allowed := allowedSet([]string{"trace.name", "span.status", "span.prompt"})
	view := filterTrace(trace, allowed, false)
	if _, ok := view["model"]; ok {
		t.Fatal("trace model leaked without authorization")
	}
	spans := view["spans"].([]map[string]any)
	if _, ok := spans[0]["output"]; ok {
		t.Fatal("span output leaked without authorization")
	}
	if _, ok := spans[0]["tool"]; ok {
		t.Fatal("tool arguments leaked without authorization")
	}
	if spans[0]["status"] != "failed" {
		t.Fatalf("authorized status = %#v", spans[0]["status"])
	}
	if _, ok := spans[0]["prompt"]; !ok {
		t.Fatal("authorized prompt is missing")
	}
	adminView := filterTrace(trace, nil, true)
	if _, ok := adminView["model"]; !ok {
		t.Fatal("admin view must include all fields")
	}
}
