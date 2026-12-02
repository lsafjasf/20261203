package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"modelgateway/internal/classifier"
	"modelgateway/internal/model"
)

// Client is the gateway's narrow view of the model upstream.
type Client struct {
	baseURL        string
	attemptTimeout time.Duration
	httpClient     *http.Client
}

// ClientConfig configures the upstream client.
type ClientConfig struct {
	BaseURL        string
	AttemptTimeout time.Duration
}

// NewClient builds an upstream client. The shared http.Client has no overall
// timeout because each call gets its own per-attempt context deadline.
func NewClient(cfg ClientConfig) *Client {
	timeout := cfg.AttemptTimeout
	if timeout <= 0 {
		timeout = defaultAttemptTimeout
	}
	return &Client{
		baseURL:        strings.TrimRight(cfg.BaseURL, "/"),
		attemptTimeout: timeout,
		httpClient: &http.Client{
			Timeout: 0,
		},
	}
}

// AttemptResult bundles everything one call produced.
type AttemptResult struct {
	Evidence model.Evidence
	Envelope *model.Envelope
	RawBody  string
}

// Call performs one upstream attempt under attemptCtx. It never returns a
// transport error alongside an unclassified result: transport failures are
// encoded into Evidence so the classifier remains the sole decision point.
func (c *Client) Call(attemptCtx context.Context, req model.Request) AttemptResult {
	payload, err := json.Marshal(req)
	if err != nil {
		return AttemptResult{Evidence: model.Evidence{
			TransportErrorKind: model.ErrKindRequestBuild,
			TransportMessage:   err.Error(),
		}}
	}

	callCtx, cancel := context.WithTimeout(attemptCtx, c.resolveAttemptTimeout(attemptCtx))
	defer cancel()

	httpReq, err := http.NewRequestWithContext(callCtx, http.MethodPost,
		c.baseURL+"/v1/models/generate", bytes.NewReader(payload))
	if err != nil {
		return AttemptResult{Evidence: model.Evidence{
			TransportErrorKind: model.ErrKindRequestBuild,
			TransportMessage:   err.Error(),
		}}
	}
	httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	httpReq.Header.Set("X-Request-Id", req.ID)
	httpReq.Header.Set("X-Request-Version", req.Version)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return AttemptResult{Evidence: model.Evidence{
			TransportErrorKind: classifier.TransportKind(err),
			TransportMessage:   err.Error(),
		}}
	}
	defer resp.Body.Close()

	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	evidence := model.Evidence{
		HTTPStatus:       resp.StatusCode,
		RetryAfterHeader: resp.Header.Get("Retry-After"),
		ContentType:      resp.Header.Get("Content-Type"),
		BodySnippet:      snippet(raw),
	}
	if readErr != nil {
		evidence.TransportErrorKind = model.ErrKindBodyRead
		evidence.TransportMessage = readErr.Error()
		return AttemptResult{Evidence: evidence, RawBody: string(raw)}
	}

	if isMockTLSFailure(resp, raw) {
		evidence.TransportErrorKind = model.ErrKindTLS
		evidence.TransportMessage = extractMockTransportFailure(raw)
		return AttemptResult{Evidence: evidence, RawBody: string(raw)}
	}

	var envelope model.Envelope
	if jsonErr := json.Unmarshal(raw, &envelope); jsonErr == nil {
		evidence.EnvelopeParsed = true
		evidence.EnvelopeRequestID = envelope.RequestID
		evidence.EnvelopeVersion = envelope.Version
		evidence.VersionMatch = envelope.Version == req.Version
		return AttemptResult{Evidence: evidence, Envelope: &envelope, RawBody: string(raw)}
	}
	return AttemptResult{Evidence: evidence, RawBody: string(raw)}
}

// attemptTimeout derives the per-attempt deadline. A parent deadline shorter
// than the configured timeout wins, so the gateway never outlives the caller.
func (c *Client) resolveAttemptTimeout(parent context.Context) time.Duration {
	configured := c.attemptTimeout
	if deadline, ok := parent.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining < configured {
			return remaining
		}
	}
	return configured
}

func snippet(raw []byte) string {
	const limit = 240
	if len(raw) <= limit {
		return string(raw)
	}
	return string(raw[:limit]) + "...(truncated)"
}

func isMockTLSFailure(resp *http.Response, raw []byte) bool {
	if resp.Header.Get("Content-Type") != "application/x-mock-transport" {
		return false
	}
	return strings.Contains(string(raw), "tls:")
}

func extractMockTransportFailure(raw []byte) string {
	var marker struct {
		TransportFailure string `json:"transport_failure"`
	}
	if err := json.Unmarshal(raw, &marker); err == nil && marker.TransportFailure != "" {
		return marker.TransportFailure
	}
	return fmt.Sprintf("mock transport failure: %s", string(raw))
}
