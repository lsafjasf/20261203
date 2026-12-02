package handoff

import (
	"encoding/json"
	"fmt"
)

// ExecuteResult reports whether the executor ran the handoff or fell back.
type ExecuteResult struct {
	HandoffID string `json:"handoffId"`
	Outcome   string `json:"outcome"` // executed | fallback
	Reason    string `json:"reason,omitempty"`
}

// requiredFields lists the handoff/v1 fields the executor relies on.
var requiredFields = []string{
	"schemaVersion", "id", "goal", "constraints",
	"evidence", "pending", "planHash", "owner", "status",
}

// Execute validates the raw payload against the supported schema before
// decoding. If the schema version is unknown or any required field is
// missing, it falls back instead of guessing fields.
func Execute(raw json.RawMessage) (*ExecuteResult, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, fmt.Errorf("decode handoff: %w", err)
	}
	var version string
	if err := json.Unmarshal(probe["schemaVersion"], &version); err != nil || version != SchemaVersion {
		id, _ := probeID(probe)
		return &ExecuteResult{
			HandoffID: id,
			Outcome:   "fallback",
			Reason:    fmt.Sprintf("unsupported schemaVersion %q, want %q", version, SchemaVersion),
		}, nil
	}
	for _, field := range requiredFields {
		if _, ok := probe[field]; !ok {
			id, _ := probeID(probe)
			return &ExecuteResult{
				HandoffID: id,
				Outcome:   "fallback",
				Reason:    fmt.Sprintf("missing required field %q", field),
			}, nil
		}
	}
	var h Handoff
	if err := json.Unmarshal(raw, &h); err != nil {
		return nil, fmt.Errorf("decode handoff: %w", err)
	}
	return &ExecuteResult{HandoffID: h.ID, Outcome: "executed"}, nil
}

func probeID(probe map[string]json.RawMessage) (string, error) {
	var id string
	if raw, ok := probe["id"]; ok {
		if err := json.Unmarshal(raw, &id); err != nil {
			return "", err
		}
	}
	return id, nil
}
