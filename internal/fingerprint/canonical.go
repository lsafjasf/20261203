package fingerprint

import "encoding/json"

// canonicalJSON serializes in a stable compact form. The shape types only use
// structs and sorted slices, so encoding/json produces deterministic output.
func canonicalJSON(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		panic("fingerprint: non-serializable shape: " + err.Error())
	}
	return raw
}
