package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"modelgateway/internal/model"
)

func TestClientPerAttemptTimeoutClassifiedAsTimeout(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(upstream.Close)

	client := NewClient(ClientConfig{BaseURL: upstream.URL, AttemptTimeout: 30 * time.Millisecond})
	result := client.Call(context.Background(), model.Request{ID: "req-slow", Version: "v1"})

	if result.Evidence.TransportErrorKind == model.ErrKindNone {
		t.Fatalf("expected a transport error, got %+v", result.Evidence)
	}
	if result.Evidence.HTTPStatus != 0 {
		t.Fatalf("timed-out call must not record an HTTP status, got %d", result.Evidence.HTTPStatus)
	}
}

func TestClientParsesEnvelopeAndBindsVersion(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"request_id":"req-1","version":"v1","ok":true}`))
	}))
	t.Cleanup(upstream.Close)

	client := NewClient(ClientConfig{BaseURL: upstream.URL, AttemptTimeout: time.Second})
	result := client.Call(context.Background(), model.Request{ID: "req-1", Version: "v1"})

	if !result.Evidence.EnvelopeParsed || !result.Evidence.VersionMatch {
		t.Fatalf("envelope evidence = %+v", result.Evidence)
	}
	if result.Envelope == nil || !result.Envelope.OK {
		t.Fatalf("envelope not decoded: %+v", result.Envelope)
	}
}

func TestClientTranslatesMockTLSMarker(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-mock-transport")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"transport_failure":"tls: bad certificate"}`))
	}))
	t.Cleanup(upstream.Close)

	client := NewClient(ClientConfig{BaseURL: upstream.URL, AttemptTimeout: time.Second})
	result := client.Call(context.Background(), model.Request{ID: "req-tls", Version: "v1"})

	if result.Evidence.TransportErrorKind != model.ErrKindTLS {
		t.Fatalf("expected TLS evidence kind, got %+v", result.Evidence)
	}
}
