// Package scenarios is the single catalog of upstream failure samples. The
// mock upstream serves these samples and the gateway UI reads the same
// catalog, so scenario names never drift between the two binaries.
package scenarios

// Scenario names accepted by the mock upstream.
const (
	OK                = "ok"
	Parameter         = "parameter"
	RateLimit         = "rate_limit"
	Timeout           = "timeout"
	Security          = "security"
	Upstream          = "upstream"
	Structure         = "structure"
	Unknown           = "unknown"
	StaleVersion      = "stale_version"
	Recover           = "recover"
	ThrottledUpstream = "throttled_upstream"
	TLSError          = "tls_error"
)

// Info describes one sample for the native operations console.
type Info struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Category    string `json:"expected_category"`
	RetrySafe   string `json:"retry_safety"`
	Description string `json:"description"`
}

// Catalog returns the canonical scenario list. Category and retry safety are
// derived from the model bindings so they cannot contradict the classifier.
func Catalog(safety func(string) string) []Info {
	entries := []Info{
		{Name: OK, Title: "正常响应", Category: "ok", Description: "HTTP 200 且信封结构、版本绑定均正确"},
		{Name: Parameter, Title: "参数错误", Category: "parameter", Description: "HTTP 400，请求参数非法，重试不安全"},
		{Name: RateLimit, Title: "限流", Category: "rate_limit", Description: "HTTP 429 并携带 Retry-After，退避后可重试"},
		{Name: ThrottledUpstream, Title: "限流型 503", Category: "rate_limit", Description: "HTTP 503 带限流标记，归为限流而非上游错误"},
		{Name: Timeout, Title: "超时", Category: "timeout", Description: "HTTP 504 网关超时，可重试"},
		{Name: Security, Title: "安全错误", Category: "security", Description: "HTTP 403 授权失败，重试不安全"},
		{Name: TLSError, Title: "TLS 异常", Category: "security", Description: "传输层证书握手失败，归为安全类"},
		{Name: Upstream, Title: "上游错误", Category: "upstream", Description: "HTTP 503 服务不可用，可重试"},
		{Name: Structure, Title: "结构错误", Category: "structure", Description: "HTTP 200 但响应体不是合法信封，重试不安全"},
		{Name: StaleVersion, Title: "旧版本响应", Category: "structure", Description: "HTTP 200 但版本/请求标识不匹配，禁止混用旧响应"},
		{Name: Recover, Title: "故障后恢复", Category: "upstream", Description: "前两次 503，第三次恢复 200，验证降级链与恢复"},
		{Name: Unknown, Title: "未知异常", Category: "unknown", Description: "HTTP 418 等无法归类信号，必须人工处理"},
	}
	for i := range entries {
		entries[i].RetrySafe = safety(entries[i].Category)
	}
	return entries
}

// Names returns just the scenario names.
func Names() []string {
	return []string{
		OK, Parameter, RateLimit, ThrottledUpstream, Timeout, Security,
		TLSError, Upstream, Structure, StaleVersion, Recover, Unknown,
	}
}

// Exists reports whether name is a known scenario.
func Exists(name string) bool {
	for _, candidate := range Names() {
		if candidate == name {
			return true
		}
	}
	return false
}
