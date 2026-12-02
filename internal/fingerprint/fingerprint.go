package fingerprint

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

	"specdiff/internal/model"
)

func Hash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return hex.EncodeToString(sum[:])
}

func Short(parts ...string) string {
	return Hash(parts...)[:16]
}

func FieldDefinition(def model.FieldDef) string {
	raw, _ := json.Marshal(def)
	return Short("field-definition", string(raw))
}

func Evidence(def model.FieldDef, productValue, baselineValue string) string {
	return Hash("evidence", FieldDefinition(def), productValue, baselineValue)
}
