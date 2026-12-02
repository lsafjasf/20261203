package mockupstream

import (
	"encoding/json"
	"net/http"
	"strconv"

	"modelgateway/internal/scenarios"
)

// serveScenario renders one deterministic sample. attempt is 1-based and
// increments per (request id, scenario) pair, which powers the stateful
// recovery path.
func (s *Server) serveScenario(w http.ResponseWriter, req upstreamRequest, attempt int) {
	switch req.Scenario {
	case scenarios.OK:
		writeJSON(w, http.StatusOK, validEnvelope(req))

	case scenarios.Parameter:
		writeJSON(w, http.StatusBadRequest, errorEnvelope(req, "invalid_parameter",
			"参数 temperature 超出允许范围 [0,2]"))

	case scenarios.RateLimit:
		writeRaw(w, http.StatusTooManyRequests, "application/json; charset=utf-8",
			mustJSON(errorEnvelope(req, "rate_limited", "账户每分钟请求数已超限")),
			map[string]string{"Retry-After": "1"})

	case scenarios.ThrottledUpstream:
		writeRaw(w, http.StatusServiceUnavailable, "application/throttle+json",
			mustJSON(errorEnvelope(req, "throttled", "上游容量保护，暂缓请求")),
			map[string]string{"Retry-After": "1"})

	case scenarios.Timeout:
		writeJSON(w, http.StatusGatewayTimeout, errorEnvelope(req, "upstream_timeout",
			"模型推理在截止时间前未返回"))

	case scenarios.Security:
		writeJSON(w, http.StatusForbidden, errorEnvelope(req, "forbidden",
			"API key 无权访问该模型"))

	case scenarios.TLSError:
		// A real TLS handshake cannot fail against a plaintext local mock, so
		// the mock emits an out-of-band marker that the gateway's transport
		// layer translates into a TLS transport error.
		writeRaw(w, http.StatusBadGateway, "application/x-mock-transport",
			`{"transport_failure":"tls: failed to verify certificate: unknown authority"}`,
			nil)

	case scenarios.Upstream:
		writeJSON(w, http.StatusServiceUnavailable, errorEnvelope(req, "unavailable",
			"模型工作进程正在重启"))

	case scenarios.Structure:
		writeRaw(w, http.StatusOK, "application/json; charset=utf-8",
			`{"request_id":"`+req.ID+`", "version": , "broken":`, nil)

	case scenarios.StaleVersion:
		// Deliberately echo another request's id and an older version so the
		// gateway's binding check must reject the response as stale.
		writeRaw(w, http.StatusOK, "application/json; charset=utf-8",
			`{"request_id":"stale-legacy-id","version":"v0.9-legacy","ok":true,"data":{"completion":"old cached answer"}}`,
			nil)

	case scenarios.Unknown:
		writeRaw(w, http.StatusTeapot, "application/json; charset=utf-8",
			mustJSON(errorEnvelope(req, "mystery", "无法归类的异常信号")), nil)

	case scenarios.Recover:
		if attempt <= 2 {
			writeJSON(w, http.StatusServiceUnavailable, errorEnvelope(req, "unavailable",
				"恢复演练中：第 "+strconv.Itoa(attempt)+" 次仍不可用"))
			return
		}
		writeJSON(w, http.StatusOK, validEnvelope(req))

	default:
		writeJSON(w, http.StatusBadRequest, errorEnvelope(req, "unknown_scenario",
			"未知场景: "+req.Scenario))
	}
}

func mustJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(raw)
}
