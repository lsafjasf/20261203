package fingerprint

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"

	"mockcontract/internal/contract"
)

// FieldShape is the type-level shape of a schema field. Descriptions and
// examples are intentionally excluded so only structural changes invalidate
// fixtures: deleted fields and type changes alter the shape.
type FieldShape struct {
	Name   string       `json:"name"`
	Type   string       `json:"type"`
	Fields []FieldShape `json:"fields,omitempty"`
	Items  *FieldShape  `json:"items,omitempty"`
	Enum   []string     `json:"enum,omitempty"`
}

type schemaShape struct {
	Type   string       `json:"type"`
	Fields []FieldShape `json:"fields,omitempty"`
	Items  *FieldShape  `json:"items,omitempty"`
	Enum   []string     `json:"enum,omitempty"`
}

type relatedShape struct {
	Rel    string `json:"rel"`
	Method string `json:"method"`
	Path   string `json:"path"`
}

// ResponseShape is the full identity of a bound mock response.
type ResponseShape struct {
	Method  string         `json:"method"`
	Path    string         `json:"path"`
	Status  int            `json:"status"`
	Kind    string         `json:"kind"`
	Schema  *schemaShape   `json:"schema,omitempty"`
	Related []relatedShape `json:"related,omitempty"`
	Error   string         `json:"error,omitempty"`
}

// Of builds the deterministic fingerprint for one contract response.
func Of(r *contract.Resource, resp *contract.APIResponse) string {
	shape := ResponseShape{
		Method: r.Method,
		Path:   r.Path,
		Status: resp.Status,
		Kind:   resp.Kind,
	}
	if resp.Schema != nil {
		shape.Schema = schemaFrom(resp.Schema)
	}
	for _, rel := range resp.Related {
		shape.Related = append(shape.Related, relatedShape{
			Rel: rel.Rel, Method: rel.Method, Path: rel.Path,
		})
	}
	sort.Slice(shape.Related, func(i, j int) bool {
		if shape.Related[i].Rel != shape.Related[j].Rel {
			return shape.Related[i].Rel < shape.Related[j].Rel
		}
		return shape.Related[i].Path < shape.Related[j].Path
	})
	if resp.Error != nil {
		shape.Error = resp.Error.Code
	}
	canonical := canonicalJSON(shape)
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

func schemaFrom(s *contract.Schema) *schemaShape {
	out := &schemaShape{Type: s.Type, Enum: append([]string(nil), s.Enum...)}
	for _, f := range s.Fields {
		out.Fields = append(out.Fields, fieldFrom(f))
	}
	sort.Slice(out.Fields, func(i, j int) bool { return out.Fields[i].Name < out.Fields[j].Name })
	if s.Items != nil {
		out.Items = fieldShapeFromSchema(s.Items)
	}
	return out
}

func fieldFrom(f contract.Field) FieldShape {
	sh := FieldShape{Name: f.Name, Type: f.Type, Enum: append([]string(nil), f.Enum...)}
	for _, child := range f.Fields {
		sh.Fields = append(sh.Fields, fieldFrom(child))
	}
	sort.Slice(sh.Fields, func(i, j int) bool { return sh.Fields[i].Name < sh.Fields[j].Name })
	if f.Items != nil {
		sh.Items = fieldShapeFromSchema(f.Items)
	}
	return sh
}

func fieldShapeFromSchema(s *contract.Schema) *FieldShape {
	sh := &FieldShape{Type: s.Type, Enum: append([]string(nil), s.Enum...)}
	for _, f := range s.Fields {
		sh.Fields = append(sh.Fields, fieldFrom(f))
	}
	sort.Slice(sh.Fields, func(i, j int) bool { return sh.Fields[i].Name < sh.Fields[j].Name })
	if s.Items != nil {
		sh.Items = fieldShapeFromSchema(s.Items)
	}
	return sh
}
