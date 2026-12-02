package contract

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
)

// Provenance records where a contract came from, so generated fixtures can
// always be traced back to their contract source.
type Provenance struct {
	SourcePath string `json:"sourcePath"`
	SHA256     string `json:"sha256"`
	Version    string `json:"version"`
}

// Load reads, validates and hashes a contract file.
func Load(path string) (*Contract, Provenance, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, Provenance{}, err
	}
	var c Contract
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, Provenance{}, fmt.Errorf("parse contract %s: %w", path, err)
	}
	if err := c.Validate(); err != nil {
		return nil, Provenance{}, fmt.Errorf("invalid contract %s: %w", path, err)
	}
	sum := sha256.Sum256(raw)
	return &c, Provenance{
		SourcePath: path,
		SHA256:     hex.EncodeToString(sum[:]),
		Version:    c.Version,
	}, nil
}

var allowedTypes = map[string]bool{
	"object": true, "array": true, "string": true,
	"integer": true, "number": true, "boolean": true,
}

// Validate checks structural rules every fixture depends on.
func (c *Contract) Validate() error {
	if c.Version == "" {
		return fmt.Errorf("version is required")
	}
	if len(c.Resources) == 0 {
		return fmt.Errorf("at least one resource is required")
	}
	seenCodes := map[string]bool{}
	for _, e := range c.Errors {
		if e.Code == "" {
			return fmt.Errorf("error entry missing code")
		}
		if seenCodes[e.Code] {
			return fmt.Errorf("duplicate error code %q", e.Code)
		}
		seenCodes[e.Code] = true
	}
	seenEndpoint := map[string]bool{}
	for _, r := range c.Resources {
		if r.Name == "" || r.Method == "" || r.Path == "" {
			return fmt.Errorf("resource missing name/method/path")
		}
		key := r.Method + " " + r.Path
		if seenEndpoint[key] {
			return fmt.Errorf("duplicate endpoint %s", key)
		}
		seenEndpoint[key] = true
		if len(r.Responses) == 0 {
			return fmt.Errorf("resource %s has no responses", r.Name)
		}
		seenStatus := map[int]bool{}
		for _, resp := range r.Responses {
			if resp.Status < 100 || resp.Status > 599 {
				return fmt.Errorf("resource %s has invalid status %d", r.Name, resp.Status)
			}
			if seenStatus[resp.Status] {
				return fmt.Errorf("resource %s repeats status %d", r.Name, resp.Status)
			}
			seenStatus[resp.Status] = true
			switch resp.Kind {
			case "success":
				if resp.Schema == nil {
					return fmt.Errorf("%s %d: success response needs schema", r.Name, resp.Status)
				}
				if err := validateSchema(resp.Schema, r.Name); err != nil {
					return err
				}
			case "error":
				if resp.Error == nil || resp.Error.Code == "" {
					return fmt.Errorf("%s %d: error response needs error.code", r.Name, resp.Status)
				}
				if !seenCodes[resp.Error.Code] {
					return fmt.Errorf("%s %d: unknown error code %q", r.Name, resp.Status, resp.Error.Code)
				}
			default:
				return fmt.Errorf("%s %d: kind must be success or error", r.Name, resp.Status)
			}
			for _, rel := range resp.Related {
				if rel.Rel == "" || rel.Method == "" || rel.Path == "" {
					return fmt.Errorf("%s %d: related link missing fields", r.Name, resp.Status)
				}
			}
		}
	}
	return nil
}

func validateSchema(s *Schema, where string) error {
	if s == nil || !allowedTypes[s.Type] {
		return fmt.Errorf("%s: schema type must be one of object/array/string/integer/number/boolean", where)
	}
	if s.Type == "object" {
		names := map[string]bool{}
		for _, f := range s.Fields {
			if f.Name == "" || !allowedTypes[f.Type] {
				return fmt.Errorf("%s: field %q has invalid type", where, f.Name)
			}
			if names[f.Name] {
				return fmt.Errorf("%s: duplicate field %q", where, f.Name)
			}
			names[f.Name] = true
			if f.Type == "object" {
				if err := validateSchema(&Schema{Type: "object", Fields: f.Fields}, where+"."+f.Name); err != nil {
					return err
				}
			}
			if f.Type == "array" {
				if f.Items == nil {
					return fmt.Errorf("%s.%s: array field needs items", where, f.Name)
				}
				if err := validateSchema(f.Items, where+"."+f.Name+"[]"); err != nil {
					return err
				}
			}
		}
	}
	if s.Type == "array" && s.Items == nil {
		return fmt.Errorf("%s: array schema needs items", where)
	}
	return nil
}
