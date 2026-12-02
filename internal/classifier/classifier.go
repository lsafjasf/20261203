// Package classifier turns the raw evidence of one upstream attempt into one
// final category and binds that category to its retry safety. It contains no
// retry loop and no I/O so that the decision stays easy to test in isolation.
package classifier

import (
	"errors"
	"net"
	"strconv"
	"strings"

	"modelgateway/internal/model"
)

// Classify maps evidence to exactly one category. The request version is used
// only for the structure/version binding check on otherwise valid envelopes.
func Classify(req model.Request, ev model.Evidence) model.Classification {
	cat, reason := classify(req, ev)

	result := model.Classification{
		Category:  cat,
		RetrySafe: model.RetrySafety[cat],
		Reason:    reason,
	}
	if ev.RetryAfterHeader != "" {
		if ms, ok := parseRetryAfter(ev.RetryAfterHeader); ok {
			result.RetryAfter = strconv.Itoa(ms) + "ms"
		}
	}
	return result
}

func classify(req model.Request, ev model.Evidence) (string, string) {
	if cat, reason, ok := classifyTransport(ev); ok {
		return cat, reason
	}

	switch {
	case ev.HTTPStatus >= 200 && ev.HTTPStatus < 300:
		return classifySuccessBody(req, ev)
	case ev.HTTPStatus == 400 || ev.HTTPStatus == 422:
		return model.CategoryParameter, "HTTP " + strconv.Itoa(ev.HTTPStatus) + " 表示请求参数不合法"
	case ev.HTTPStatus == 401 || ev.HTTPStatus == 403:
		return model.CategorySecurity, "HTTP " + strconv.Itoa(ev.HTTPStatus) + " 表示鉴权或授权失败"
	case ev.HTTPStatus == 429:
		return model.CategoryRateLimit, "HTTP 429 触发请求配额或限流"
	case ev.HTTPStatus == 504:
		return model.CategoryTimeout, "HTTP 504 表示上游处理超时"
	case ev.HTTPStatus == 503 && isThrottled(ev):
		return model.CategoryRateLimit, "HTTP 503 携带限流标记，按限流处理"
	case ev.HTTPStatus == 500 || ev.HTTPStatus == 502 || ev.HTTPStatus == 503:
		return model.CategoryUpstream, "HTTP " + strconv.Itoa(ev.HTTPStatus) + " 表示上游服务不可用"
	case ev.HTTPStatus >= 500 && ev.HTTPStatus < 600:
		return model.CategoryUpstream, "HTTP " + strconv.Itoa(ev.HTTPStatus) + " 属于上游 5xx 故障"
	default:
		return model.CategoryUnknown, "HTTP " + strconv.Itoa(ev.HTTPStatus) + " 无法匹配任何已知类别"
	}
}

func classifySuccessBody(req model.Request, ev model.Evidence) (string, string) {
	if !ev.EnvelopeParsed {
		return model.CategoryStructure, "HTTP 200 但响应体无法解析为约定信封"
	}
	if ev.EnvelopeRequestID != "" && ev.EnvelopeRequestID != req.ID {
		return model.CategoryStructure, "响应 request_id 与当前请求不一致，疑似串号旧响应"
	}
	if !ev.VersionMatch {
		return model.CategoryStructure, "响应版本 " + ev.EnvelopeVersion + " 与请求版本 " + req.Version + " 不匹配"
	}
	return model.CategoryOK, "响应结构与请求版本绑定校验通过"
}

func classifyTransport(ev model.Evidence) (string, string, bool) {
	switch ev.TransportErrorKind {
	case model.ErrKindNone:
		return "", "", false
	case model.ErrKindContext, model.ErrKindTimeout, model.ErrKindLocalTimeout:
		return model.CategoryTimeout, "本地等待上游响应超时: " + ev.TransportMessage, true
	case model.ErrKindTLS:
		return model.CategorySecurity, "TLS/证书握手失败: " + ev.TransportMessage, true
	case model.ErrKindConnection:
		return model.CategoryUpstream, "上游连接失败: " + ev.TransportMessage, true
	case model.ErrKindBodyRead:
		return model.CategoryStructure, "响应体读取中断，结构不完整: " + ev.TransportMessage, true
	case model.ErrKindRequestBuild:
		return model.CategoryParameter, "请求构造失败: " + ev.TransportMessage, true
	default:
		return model.CategoryUnknown, "无法识别的传输错误: " + ev.TransportMessage, true
	}
}

func isThrottled(ev model.Evidence) bool {
	return ev.RetryAfterHeader != "" || strings.Contains(strings.ToLower(ev.ContentType), "throttle")
}

// TransportKind inspects a concrete transport error and returns the evidence
// kind used by the classifier. Keeping this here means the safety mapping for
// transport failures lives next to every other classification rule.
func TransportKind(err error) string {
	if err == nil {
		return model.ErrKindNone
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return model.ErrKindTimeout
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "deadline exceeded"), strings.Contains(msg, "context canceled"):
		return model.ErrKindContext
	case strings.Contains(msg, "tls:") || strings.Contains(msg, "certificate"):
		return model.ErrKindTLS
	case strings.Contains(msg, "connection refused"),
		strings.Contains(msg, "connection reset"),
		strings.Contains(msg, "broken pipe"),
		strings.Contains(msg, "no such host"),
		strings.Contains(msg, "eof"):
		return model.ErrKindConnection
	default:
		return model.ErrKindUnknownDialer
	}
}

// parseRetryAfter accepts an integer number of seconds or an HTTP-date and
// returns milliseconds. HTTP-date support is intentionally dependency-free.
func parseRetryAfter(value string) (int, bool) {
	value = strings.TrimSpace(value)
	if seconds, err := strconv.Atoi(value); err == nil {
		return seconds * 1000, true
	}
	if t, err := parseHTTPDate(value); err == nil {
		ms := int(timeUntil(t).Milliseconds())
		if ms < 0 {
			ms = 0
		}
		return ms, true
	}
	return 0, false
}
