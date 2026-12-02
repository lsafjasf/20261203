package classifier

import (
	"errors"
	"net"
	"testing"

	"modelgateway/internal/model"
)

func validRequest() model.Request {
	return model.Request{ID: "req-1", Version: "v1", Scenario: "ok"}
}

func TestClassifyStatusMatrix(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		headers  map[string]string
		wantCat  string
		wantSafe string
	}{
		{"parameter 400", 400, nil, model.CategoryParameter, model.RetryUnsafe},
		{"parameter 422", 422, nil, model.CategoryParameter, model.RetryUnsafe},
		{"security 401", 401, nil, model.CategorySecurity, model.RetryUnsafe},
		{"security 403", 403, nil, model.CategorySecurity, model.RetryUnsafe},
		{"rate limit 429", 429, map[string]string{"Retry-After": "2"}, model.CategoryRateLimit, model.RetrySafe},
		{"timeout 504", 504, nil, model.CategoryTimeout, model.RetrySafe},
		{"upstream 500", 500, nil, model.CategoryUpstream, model.RetrySafe},
		{"upstream 502", 502, nil, model.CategoryUpstream, model.RetrySafe},
		{"upstream 503", 503, nil, model.CategoryUpstream, model.RetrySafe},
		{"throttled 503", 503, map[string]string{"Retry-After": "1"}, model.CategoryRateLimit, model.RetrySafe},
		{"unknown 418", 418, nil, model.CategoryUnknown, model.RetryUnsafe},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev := model.Evidence{HTTPStatus: tc.status}
			for key, value := range tc.headers {
				if key == "Retry-After" {
					ev.RetryAfterHeader = value
				}
			}
			got := Classify(validRequest(), ev)
			if got.Category != tc.wantCat {
				t.Fatalf("category = %q, want %q", got.Category, tc.wantCat)
			}
			if got.RetrySafe != tc.wantSafe {
				t.Fatalf("retry safety = %q, want %q", got.RetrySafe, tc.wantSafe)
			}
		})
	}
}

func TestClassifySuccessBodyStructure(t *testing.T) {
	req := validRequest()

	t.Run("malformed envelope is structure error", func(t *testing.T) {
		ev := model.Evidence{HTTPStatus: 200, EnvelopeParsed: false}
		got := Classify(req, ev)
		if got.Category != model.CategoryStructure || got.RetrySafe != model.RetryUnsafe {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("version mismatch is structure error", func(t *testing.T) {
		ev := model.Evidence{
			HTTPStatus:        200,
			EnvelopeParsed:    true,
			EnvelopeVersion:   "v0.9-legacy",
			VersionMatch:      false,
			EnvelopeRequestID: req.ID,
		}
		got := Classify(req, ev)
		if got.Category != model.CategoryStructure {
			t.Fatalf("got category %q", got.Category)
		}
	})

	t.Run("cross-request id is stale structure error", func(t *testing.T) {
		ev := model.Evidence{
			HTTPStatus:        200,
			EnvelopeParsed:    true,
			EnvelopeRequestID: "someone-else",
			EnvelopeVersion:   req.Version,
			VersionMatch:      true,
		}
		got := Classify(req, ev)
		if got.Category != model.CategoryStructure {
			t.Fatalf("got category %q", got.Category)
		}
	})

	t.Run("bound envelope is ok", func(t *testing.T) {
		ev := model.Evidence{
			HTTPStatus:        200,
			EnvelopeParsed:    true,
			EnvelopeRequestID: req.ID,
			EnvelopeVersion:   req.Version,
			VersionMatch:      true,
		}
		got := Classify(req, ev)
		if got.Category != model.CategoryOK {
			t.Fatalf("got category %q", got.Category)
		}
	})
}

func TestClassifyTransport(t *testing.T) {
	cases := []struct {
		kind     string
		wantCat  string
		wantSafe string
	}{
		{model.ErrKindTimeout, model.CategoryTimeout, model.RetrySafe},
		{model.ErrKindContext, model.CategoryTimeout, model.RetrySafe},
		{model.ErrKindTLS, model.CategorySecurity, model.RetryUnsafe},
		{model.ErrKindConnection, model.CategoryUpstream, model.RetrySafe},
		{model.ErrKindBodyRead, model.CategoryStructure, model.RetryUnsafe},
		{model.ErrKindRequestBuild, model.CategoryParameter, model.RetryUnsafe},
		{model.ErrKindUnknownDialer, model.CategoryUnknown, model.RetryUnsafe},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			ev := model.Evidence{TransportErrorKind: tc.kind, TransportMessage: "x"}
			got := Classify(validRequest(), ev)
			if got.Category != tc.wantCat || got.RetrySafe != tc.wantSafe {
				t.Fatalf("got %+v, want %s/%s", got, tc.wantCat, tc.wantSafe)
			}
		})
	}
}

func TestRetryAfterParsing(t *testing.T) {
	if ms, ok := parseRetryAfter("3"); !ok || ms != 3000 {
		t.Fatalf("integer retry-after = %d/%v", ms, ok)
	}
	if _, ok := parseRetryAfter("not-a-date"); ok {
		t.Fatal("expected invalid retry-after to fail")
	}
}

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestTransportKind(t *testing.T) {
	var netErr net.Error = timeoutErr{}
	if got := TransportKind(netErr); got != model.ErrKindTimeout {
		t.Fatalf("net timeout -> %s", got)
	}
	if got := TransportKind(errors.New("tls: bad certificate")); got != model.ErrKindTLS {
		t.Fatalf("tls -> %s", got)
	}
	if got := TransportKind(errors.New("connection refused")); got != model.ErrKindConnection {
		t.Fatalf("connection -> %s", got)
	}
	if got := TransportKind(errors.New("something brand new")); got != model.ErrKindUnknownDialer {
		t.Fatalf("unknown -> %s", got)
	}
}

func TestEveryCategoryHasSafetyBinding(t *testing.T) {
	for _, category := range model.Categories {
		safety, ok := model.RetrySafety[category]
		if !ok {
			t.Fatalf("category %s has no safety binding", category)
		}
		if safety != model.RetrySafe && safety != model.RetryUnsafe {
			t.Fatalf("category %s bound to invalid safety %s", category, safety)
		}
	}
}
