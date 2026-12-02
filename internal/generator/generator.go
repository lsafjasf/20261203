package generator

import (
	"hash/fnv"
	"math/rand"

	"mockcontract/internal/contract"
)

// Fixture is one generated mock sample bound to a contract response.
type Fixture struct {
	ID          string              `json:"id"`
	Method      string              `json:"method"`
	Path        string              `json:"path"`
	Status      int                 `json:"status"`
	Kind        string              `json:"kind"`
	Fingerprint string              `json:"fingerprint"`
	Provenance  contract.Provenance `json:"provenance"`
	Manual      bool                `json:"manual"`
	Body        any                 `json:"body"`
}

// Generate deterministically builds a fixture for a bound response.
// The RNG seed derives only from the fingerprint and field paths, so the same
// contract input always produces the same sample.
func Generate(fp string, r *contract.Resource, resp *contract.APIResponse, prov contract.Provenance) Fixture {
	rng := newRNG(fp)
	fixture := Fixture{
		ID:          r.Method + " " + r.Path + " -> " + itoa(resp.Status),
		Method:      r.Method,
		Path:        r.Path,
		Status:      resp.Status,
		Kind:        resp.Kind,
		Fingerprint: fp,
		Provenance:  prov,
		Body:        map[string]any{},
	}
	if resp.Kind == "success" && resp.Schema != nil {
		fixture.Body = valueForSchema(rng, fp, "$", resp.Schema)
		return fixture
	}
	if resp.Kind == "error" && resp.Error != nil {
		fixture.Body = map[string]any{
			"error": map[string]any{
				"code":    resp.Error.Code,
				"message": pickMessage(r, resp, rng, fp),
				"traceId": stringValue(rng, fp+".$error.traceId"),
			},
		}
	}
	return fixture
}

func newRNG(seedText string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(seedText))
	return rand.New(rand.NewSource(int64(h.Sum64())))
}

// pathRNG gives every field its own stable stream while staying deterministic.
func pathRNG(baseSeed, path string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(baseSeed + "|" + path))
	return rand.New(rand.NewSource(int64(h.Sum64())))
}

func pickMessage(r *contract.Resource, resp *contract.APIResponse, rng *rand.Rand, fp string) string {
	_ = rng
	return "request to " + r.Method + " " + r.Path + " failed with " + itoa(resp.Status)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
