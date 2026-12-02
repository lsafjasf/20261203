package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

var ErrMaskingUnavailable = errors.New("masking policy is unavailable")

type maskRule struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Pattern string `json:"pattern"`
	re      *regexp.Regexp
}

type maskPolicyFile struct {
	ExtraRules    []maskRule        `json:"extra_rules"`
	SensitiveKeys map[string]string `json:"sensitive_keys"`
}

type Masker struct {
	hashKey       []byte
	rules         []maskRule
	sensitiveKeys map[string]string
	configErr     error
}

type maskContext struct {
	TraceID      string
	SpanID       string
	correlations []HashCorrelation
	seen         map[string]struct{}
}

func defaultMaskRules() ([]maskRule, error) {
	raw := []maskRule{
		{Name: "openai_api_key", Kind: "api_key", Pattern: `\bsk-(?:(?:proj|svcacct|admin)-)?[A-Za-z0-9_-]{16,}\b`},
		{Name: "aws_access_key", Kind: "api_key", Pattern: `\bAKIA[0-9A-Z]{16}\b`},
		{Name: "github_token", Kind: "api_key", Pattern: `\bgh[pousr]_[A-Za-z0-9]{30,}\b`},
		{Name: "pem_private_key", Kind: "api_key", Pattern: `(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`},
		{Name: "jwt", Kind: "tool_credential", Pattern: `\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`},
		{Name: "bearer_token", Kind: "tool_credential", Pattern: `(?i)\bBearer\s+[A-Za-z0-9._~+/=-]{12,}`},
		{Name: "basic_auth", Kind: "tool_credential", Pattern: `(?i)\bBasic\s+[A-Za-z0-9+/=]{12,}`},
		{Name: "credential_assignment", Kind: "tool_credential", Pattern: `(?i)\b(?:password|passwd|pwd|secret|api[_-]?key|access[_-]?token|refresh[_-]?token|client[_-]?secret)\s*[:=]\s*["']?[^\s"',;}\]]{6,}`},
		{Name: "url_credentials", Kind: "tool_credential", Pattern: `(?i)\b[a-z][a-z0-9+.-]*://[^:/@\s]+:[^@\s/]+@`},
		{Name: "email", Kind: "personal_data", Pattern: `\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`},
		{Name: "cn_id_card", Kind: "personal_data", Pattern: `\b[1-9]\d{5}(?:18|19|20)\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])\d{3}[\dXx]\b`},
		{Name: "cn_phone", Kind: "personal_data", Pattern: `(?:\+?86[-\s]?)?1[3-9]\d{9}`},
		{Name: "labeled_name", Kind: "personal_data", Pattern: `(?i)(?:姓名|客户姓名|联系人|客户|用户|签署人|name)\s*[:：]\s*(?:(?:姓名|客户姓名|联系人|客户|用户|签署人|name)\s*[:：]\s*)?[A-Za-z\p{Han}·.]{2,20}(?:\s+[A-Za-z\p{Han}·.]{1,20})?`},
		{Name: "labeled_address", Kind: "personal_data", Pattern: `(?i)(?:地址|住址|address)\s*[:：]\s*[^\n,;]{6,80}`},
	}

	for i := range raw {
		re, err := regexp.Compile(raw[i].Pattern)
		if err != nil {
			return nil, fmt.Errorf("compile built-in rule %q: %w", raw[i].Name, err)
		}
		raw[i].re = re
	}
	return raw, nil
}

func defaultSensitiveKeys() map[string]string {
	return map[string]string{
		"password":         "tool_credential",
		"passwd":           "tool_credential",
		"pwd":              "tool_credential",
		"secret":           "tool_credential",
		"client_secret":    "tool_credential",
		"api_key":          "api_key",
		"apikey":           "api_key",
		"access_key":       "api_key",
		"secret_key":       "api_key",
		"private_key":      "tool_credential",
		"access_token":     "tool_credential",
		"refresh_token":    "tool_credential",
		"id_token":         "tool_credential",
		"token":            "tool_credential",
		"authorization":    "tool_credential",
		"auth":             "tool_credential",
		"cookie":           "tool_credential",
		"set-cookie":       "tool_credential",
		"credentials":      "tool_credential",
		"tool_credentials": "tool_credential",
		"email":            "personal_data",
		"phone":            "personal_data",
		"mobile":           "personal_data",
		"address":          "personal_data",
		"name":             "personal_data",
		"full_name":        "personal_data",
		"contact_name":     "personal_data",
		"owner":            "personal_data",
		"id_card":          "personal_data",
		"national_id":      "personal_data",
	}
}

func NewMaskerFromEnv() (*Masker, error) {
	hashKey := os.Getenv("MASK_HASH_KEY")
	if hashKey == "" {
		hashKey = "tracewatch-local-mock-hash-key"
	}

	m := &Masker{
		hashKey:       []byte(hashKey),
		sensitiveKeys: defaultSensitiveKeys(),
	}

	rules, err := defaultMaskRules()
	if err != nil {
		m.configErr = err
		return m, err
	}
	m.rules = rules

	policyPath := os.Getenv("MASK_POLICY_FILE")
	if policyPath == "" {
		return m, nil
	}

	data, err := os.ReadFile(policyPath)
	if err != nil {
		err = fmt.Errorf("read masking policy %s: %w", policyPath, err)
		m.configErr = err
		return m, err
	}

	var policy maskPolicyFile
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&policy); err != nil {
		err = fmt.Errorf("parse masking policy %s: %w", policyPath, err)
		m.configErr = err
		return m, err
	}

	for i := range policy.ExtraRules {
		rule := policy.ExtraRules[i]
		if strings.TrimSpace(rule.Name) == "" || strings.TrimSpace(rule.Kind) == "" {
			err = fmt.Errorf("masking policy rule %d requires name and kind", i+1)
			m.configErr = err
			return m, err
		}
		re, compileErr := regexp.Compile(rule.Pattern)
		if compileErr != nil {
			err = fmt.Errorf("compile custom rule %q: %w", rule.Name, compileErr)
			m.configErr = err
			return m, err
		}
		if re.MatchString("") {
			err = fmt.Errorf("custom rule %q must not match an empty string", rule.Name)
			m.configErr = err
			return m, err
		}
		rule.re = re
		m.rules = append(m.rules, rule)
	}

	for key, kind := range policy.SensitiveKeys {
		normalized := normalizeFieldKey(key)
		if normalized == "" || strings.TrimSpace(kind) == "" {
			err = fmt.Errorf("invalid sensitive field mapping %q", key)
			m.configErr = err
			return m, err
		}
		m.sensitiveKeys[normalized] = strings.TrimSpace(kind)
	}
	return m, nil
}

func normalizeFieldKey(key string) string {
	key = strings.ToLower(strings.TrimSpace(key))
	key = strings.ReplaceAll(key, "-", "_")
	return key
}

func (m *Masker) Ready() bool {
	return m != nil && m.configErr == nil
}

func (m *Masker) ConfigError() string {
	if m == nil || m.configErr == nil {
		return ""
	}
	return m.configErr.Error()
}

func (m *Masker) MaskTrace(trace *Trace) ([]HashCorrelation, error) {
	if trace == nil {
		return nil, errors.New("trace is required")
	}
	if m == nil || m.configErr != nil {
		if m != nil && m.configErr != nil {
			return nil, fmt.Errorf("%w: %v", ErrMaskingUnavailable, m.configErr)
		}
		return nil, ErrMaskingUnavailable
	}

	ctx := &maskContext{
		TraceID: trace.ID,
		seen:    make(map[string]struct{}),
	}
	var err error
	trace.Name, err = m.maskText(trace.Name, "trace.name", "", ctx)
	if err != nil {
		return nil, err
	}
	trace.Model, err = m.maskText(trace.Model, "trace.model", "", ctx)
	if err != nil {
		return nil, err
	}

	for i := range trace.Spans {
		span := &trace.Spans[i]
		ctx.TraceID = trace.ID
		ctx.SpanID = span.ID
		if span.Name, err = m.maskText(span.Name, "span.name", "", ctx); err != nil {
			return nil, err
		}
		if span.Model, err = m.maskText(span.Model, "span.model", "", ctx); err != nil {
			return nil, err
		}
		if span.Prompt, err = m.maskText(span.Prompt, "span.prompt", "", ctx); err != nil {
			return nil, err
		}
		if span.Output, err = m.maskText(span.Output, "span.output", "", ctx); err != nil {
			return nil, err
		}
		if span.Error, err = m.maskText(span.Error, "span.error", "", ctx); err != nil {
			return nil, err
		}
		if span.Tool != nil {
			if span.Tool.Name, err = m.maskText(span.Tool.Name, "span.tool.name", "", ctx); err != nil {
				return nil, err
			}
			maskedArgs, maskErr := m.maskMap(span.Tool.Arguments, "span.tool.arguments", "", ctx)
			if maskErr != nil {
				return nil, maskErr
			}
			span.Tool.Arguments = maskedArgs
		}
		if span.Attributes != nil {
			maskedAttrs, maskErr := m.maskMap(span.Attributes, "span.attributes", "", ctx)
			if maskErr != nil {
				return nil, maskErr
			}
			span.Attributes = maskedAttrs
		}
	}
	return ctx.correlations, nil
}

func (m *Masker) maskMap(input map[string]any, path, forcedKind string, ctx *maskContext) (map[string]any, error) {
	if input == nil {
		return nil, nil
	}
	output := make(map[string]any, len(input))
	for key, value := range input {
		key = strings.TrimSpace(key)
		if key == "" {
			return nil, fmt.Errorf("empty field name at %s", path)
		}
		kind := forcedKind
		if kind == "" {
			kind = m.sensitiveKeys[normalizeFieldKey(key)]
		}
		masked, err := m.maskValue(value, path+"."+key, kind, ctx)
		if err != nil {
			return nil, err
		}
		output[key] = masked
	}
	return output, nil
}

func (m *Masker) maskValue(value any, path, forcedKind string, ctx *maskContext) (any, error) {
	switch typed := value.(type) {
	case nil:
		return nil, nil
	case string:
		if forcedKind != "" {
			if typed == "" {
				return typed, nil
			}
			return m.tokenFor(forcedKind, typed, path, ctx), nil
		}
		return m.maskText(typed, path, "", ctx)
	case map[string]any:
		return m.maskMap(typed, path, forcedKind, ctx)
	case []any:
		output := make([]any, len(typed))
		for i, item := range typed {
			masked, err := m.maskValue(item, fmt.Sprintf("%s[%d]", path, i), forcedKind, ctx)
			if err != nil {
				return nil, err
			}
			output[i] = masked
		}
		return output, nil
	case float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, json.Number, bool:
		if forcedKind != "" {
			return m.tokenFor(forcedKind, fmt.Sprint(typed), path, ctx), nil
		}
		return typed, nil
	default:
		return nil, fmt.Errorf("unsupported value type %T at %s", value, path)
	}
}

func (m *Masker) maskText(value, field, forcedKind string, ctx *maskContext) (string, error) {
	if value == "" {
		return value, nil
	}
	if forcedKind != "" {
		return m.tokenFor(forcedKind, value, field, ctx), nil
	}

	type textMatch struct {
		start int
		end   int
		order int
		kind  string
	}
	matches := make([]textMatch, 0, 4)
	for order, rule := range m.rules {
		if rule.re == nil {
			return "", fmt.Errorf("%w: rule %q is not compiled", ErrMaskingUnavailable, rule.Name)
		}
		for _, location := range rule.re.FindAllStringIndex(value, -1) {
			matches = append(matches, textMatch{
				start: location[0],
				end:   location[1],
				order: order,
				kind:  rule.Kind,
			})
		}
	}
	if len(matches) == 0 {
		return value, nil
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].start != matches[j].start {
			return matches[i].start < matches[j].start
		}
		if matches[i].end != matches[j].end {
			return matches[i].end > matches[j].end
		}
		return matches[i].order < matches[j].order
	})

	var builder strings.Builder
	cursor := 0
	lastEnd := -1
	for _, match := range matches {
		if match.start < lastEnd {
			continue
		}
		builder.WriteString(value[cursor:match.start])
		builder.WriteString(m.tokenFor(match.kind, value[match.start:match.end], field, ctx))
		cursor = match.end
		lastEnd = match.end
	}
	builder.WriteString(value[cursor:])
	return builder.String(), nil
}

func (m *Masker) tokenFor(kind, raw, field string, ctx *maskContext) string {
	digest := m.hash(raw)
	key := digest + "|" + ctx.TraceID + "|" + ctx.SpanID + "|" + field
	if _, exists := ctx.seen[key]; !exists {
		ctx.seen[key] = struct{}{}
		ctx.correlations = append(ctx.correlations, HashCorrelation{
			Hash:      digest,
			Token:     maskedToken(kind, digest),
			Kind:      kind,
			TraceID:   ctx.TraceID,
			SpanID:    ctx.SpanID,
			Field:     field,
			CreatedAt: nowUTC(),
		})
	}
	return maskedToken(kind, digest)
}

func (m *Masker) hash(raw string) string {
	mac := hmac.New(sha256.New, m.hashKey)
	_, _ = mac.Write([]byte(raw))
	return hex.EncodeToString(mac.Sum(nil))
}

func maskedToken(kind, digest string) string {
	if strings.TrimSpace(kind) == "" {
		kind = "sensitive"
	}
	prefix := digest
	if len(prefix) > 12 {
		prefix = prefix[:12]
	}
	return "[REDACTED:" + kind + ":" + prefix + "]"
}

func collectHashKinds(correlations []HashCorrelation) map[string]string {
	out := make(map[string]string, len(correlations))
	for _, correlation := range correlations {
		out[correlation.Hash] = correlation.Kind
	}
	return out
}

func sortedKinds(kinds map[string]string) []string {
	set := make(map[string]struct{})
	for _, kind := range kinds {
		set[kind] = struct{}{}
	}
	out := make([]string, 0, len(set))
	for kind := range set {
		out = append(out, kind)
	}
	sort.Strings(out)
	return out
}
