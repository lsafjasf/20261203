package redact

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

var testPolicies = []Policy{
	{ID: "email-default", Field: "**.email", Callers: []string{"*"}, Strategy: "mask", Required: true},
	{ID: "email-gpt", Field: "**.email", Models: []string{"gpt-*"}, Strategy: "tokenize", Required: true},
	{ID: "key-drop", Field: "**.api_key", Strategy: "drop", Required: true},
}

func TestScopeSpecificStrategy(t *testing.T) {
	payload := json.RawMessage(`{"user": {"email": "a@b.com", "api_key": "sk-1"}}`)

	res, err := Apply(payload, testPolicies, Scope{Caller: "c", Model: "gpt-5.2", Purpose: "chat"})
	if err != nil {
		t.Fatal(err)
	}
	out := string(res.Redacted)
	if !strings.Contains(out, "[REDACTED:rtk_") {
		t.Fatalf("expected tokenized email for gpt model, got %s", out)
	}
	if strings.Contains(out, "api_key") || strings.Contains(out, "sk-1") {
		t.Fatalf("expected api_key dropped, got %s", out)
	}
	if len(res.Mappings) != 1 || res.Mappings[0].Original != "a@b.com" {
		t.Fatalf("expected one recovery mapping, got %+v", res.Mappings)
	}

	res, err = Apply(payload, testPolicies, Scope{Caller: "c", Model: "qwen3-max", Purpose: "chat"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(res.Redacted), `"***"`) {
		t.Fatalf("expected masked email for other models, got %s", res.Redacted)
	}
}

func TestFailClosedOnRequiredPolicy(t *testing.T) {
	policies := []Policy{
		{ID: "bad", Field: "**.secret", Strategy: "does-not-exist", Required: true},
	}
	_, err := Apply(json.RawMessage(`{"secret": "x"}`), policies, Scope{})
	if !errors.Is(err, ErrRedactionFailed) {
		t.Fatalf("expected ErrRedactionFailed, got %v", err)
	}
}

func TestInvalidJSONTerminates(t *testing.T) {
	_, err := Apply(json.RawMessage(`{not json`), testPolicies, Scope{})
	if !errors.Is(err, ErrRedactionFailed) {
		t.Fatalf("expected ErrRedactionFailed, got %v", err)
	}
}
