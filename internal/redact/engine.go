package redact

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ErrRedactionFailed aborts use of a tool result when a required policy
// cannot be applied (fail-closed).
var ErrRedactionFailed = errors.New("redaction failed: tool result terminated")

// Hit records one hidden fragment. The original value is never stored here;
// only its length and digest are kept for audit.
type Hit struct {
	Path      string `json:"path"`
	PolicyID  string `json:"policy_id"`
	Strategy  string `json:"strategy"`
	HiddenLen int    `json:"hidden_len"`
	ValueSHA  string `json:"value_sha256"`
	Token     string `json:"token,omitempty"`
}

// Mapping lets an auditor recover a tokenized fragment.
type Mapping struct {
	Token    string `json:"token"`
	Path     string `json:"path"`
	Original string `json:"original"`
}

// Result is the outcome of redacting one tool result.
type Result struct {
	Redacted json.RawMessage `json:"redacted"`
	Hits     []Hit           `json:"hits"`
	Mappings []Mapping       `json:"mappings,omitempty"`
}

// Apply walks the tool result payload and redacts every field covered by a
// policy for the given scope. Any failure on a required policy aborts the
// whole result.
func Apply(payload json.RawMessage, policies []Policy, scope Scope) (*Result, error) {
	var doc any
	if err := json.Unmarshal(payload, &doc); err != nil {
		return nil, fmt.Errorf("%w: invalid JSON payload: %v", ErrRedactionFailed, err)
	}
	res := &Result{}
	if err := walk(doc, "", policies, scope, res); err != nil {
		return nil, err
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("%w: re-encode: %v", ErrRedactionFailed, err)
	}
	res.Redacted = out
	return res, nil
}

func walk(node any, path string, policies []Policy, scope Scope, res *Result) error {
	switch v := node.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			child := k
			if path != "" {
				child = path + "." + k
			}
			pol, ok := Match(policies, child, scope)
			if ok {
				repl, drop, err := applyStrategy(pol, v[k], child, res)
				if err != nil {
					if pol.Required {
						return fmt.Errorf("%w: policy %s on %s: %v", ErrRedactionFailed, pol.ID, child, err)
					}
					continue
				}
				if drop {
					delete(v, k)
					continue
				}
				v[k] = repl
				continue
			}
			if err := walk(v[k], child, policies, scope, res); err != nil {
				return err
			}
		}
	case []any:
		for i, item := range v {
			child := fmt.Sprintf("%s[%d]", path, i)
			if err := walk(item, child, policies, scope, res); err != nil {
				return err
			}
		}
	}
	return nil
}

func applyStrategy(pol Policy, value any, path string, res *Result) (repl any, drop bool, err error) {
	original, ok := value.(string)
	if !ok {
		raw, merr := json.Marshal(value)
		if merr != nil {
			return nil, false, fmt.Errorf("non-string value cannot be encoded: %v", merr)
		}
		original = string(raw)
	}
	sum := sha256.Sum256([]byte(original))
	hit := Hit{
		Path:      path,
		PolicyID:  pol.ID,
		Strategy:  pol.Strategy,
		HiddenLen: len(original),
		ValueSHA:  hex.EncodeToString(sum[:]),
	}
	switch pol.Strategy {
	case StrategyMask:
		res.Hits = append(res.Hits, hit)
		return "***", false, nil
	case StrategyPartial:
		keep := intParam(pol.Params, "keep_start", 2)
		if keep < 0 || keep > len(original) {
			return nil, false, fmt.Errorf("invalid keep_start %d", keep)
		}
		res.Hits = append(res.Hits, hit)
		return original[:keep] + strings.Repeat("*", max(len(original)-keep, 3)), false, nil
	case StrategyHash:
		res.Hits = append(res.Hits, hit)
		return "sha256:" + hit.ValueSHA[:12], false, nil
	case StrategyTokenize:
		token, terr := newToken()
		if terr != nil {
			return nil, false, terr
		}
		hit.Token = token
		res.Hits = append(res.Hits, hit)
		res.Mappings = append(res.Mappings, Mapping{Token: token, Path: path, Original: original})
		return "[REDACTED:" + token + "]", false, nil
	case StrategyDrop:
		res.Hits = append(res.Hits, hit)
		return nil, true, nil
	default:
		return nil, false, fmt.Errorf("unknown strategy %q", pol.Strategy)
	}
}

func intParam(params map[string]any, key string, def int) int {
	if params == nil {
		return def
	}
	if f, ok := params[key].(float64); ok {
		return int(f)
	}
	return def
}

func newToken() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("token generation: %v", err)
	}
	return "rtk_" + hex.EncodeToString(buf), nil
}
