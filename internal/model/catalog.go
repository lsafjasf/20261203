package model

// FieldDef is a versioned definition for one product description field.
type FieldDef struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Type      string `json:"type"`
	Unit      string `json:"unit,omitempty"`
	Normalize string `json:"normalize,omitempty"`
	Help      string `json:"help,omitempty"`
}

// SpecVersion controls which description fields and normalization rules apply.
type SpecVersion struct {
	ID         string     `json:"id"`
	Label      string     `json:"label"`
	ReleasedAt string     `json:"releasedAt"`
	Status     string     `json:"status"`
	Summary    string     `json:"summary"`
	Fields     []FieldDef `json:"fields"`
}

type FieldSet map[string]string

// Product is supplied by the local mock catalog.
type Product struct {
	ID      string              `json:"id"`
	Name    string              `json:"name"`
	SKU     string              `json:"sku"`
	Tagline string              `json:"tagline"`
	Accent  string              `json:"accent"`
	Fields  map[string]FieldSet `json:"fields"`
}

// BaselineSeed describes the mock source used to create persisted baselines.
type BaselineSeed struct {
	ID                   string              `json:"id"`
	Name                 string              `json:"name"`
	Kind                 string              `json:"kind"`
	Manual               bool                `json:"manual"`
	InitialSpecVersionID string              `json:"initialSpecVersionId"`
	FieldSets            map[string]FieldSet `json:"fieldSets"`
	Note                 string              `json:"note"`
}

// DiffCandidate is mock-authored context attached to a concrete field diff.
type DiffCandidate struct {
	ID            string `json:"id"`
	SpecVersionID string `json:"specVersionId"`
	ProductID     string `json:"productId"`
	BaselineID    string `json:"baselineId,omitempty"`
	FieldKey      string `json:"fieldKey"`
	Severity      string `json:"severity"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	Suggestion    string `json:"suggestion"`
}

type Catalog struct {
	Source         string          `json:"source"`
	SpecVersions   []SpecVersion   `json:"specVersions"`
	Products       []Product       `json:"products"`
	Baselines      []BaselineSeed  `json:"baselines"`
	DiffCandidates []DiffCandidate `json:"diffCandidates"`
}
