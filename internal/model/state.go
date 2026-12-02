package model

type Baseline struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	Manual        bool     `json:"manual"`
	Locked        bool     `json:"locked"`
	SpecVersionID string   `json:"specVersionId"`
	Values        FieldSet `json:"values"`
	Revision      int      `json:"revision"`
	UpdatedAt     string   `json:"updatedAt"`
}

type ComparisonContext struct {
	ProductID     string `json:"productId"`
	BaselineID    string `json:"baselineId"`
	SpecVersionID string `json:"specVersionId"`
}

type VersionMismatch struct {
	Source   string `json:"source"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Message  string `json:"message"`
}

type VersionBinding struct {
	SpecVersionID       string            `json:"specVersionId"`
	SpecVersionLabel    string            `json:"specVersionLabel"`
	BaselineID          string            `json:"baselineId"`
	BaselineName        string            `json:"baselineName"`
	BaselineSpecVersion string            `json:"baselineSpecVersionId"`
	BaselineManual      bool              `json:"baselineManual"`
	ProductID           string            `json:"productId"`
	ProductName         string            `json:"productName"`
	ProductSpecVersion  string            `json:"productSpecVersionId"`
	Mixed               bool              `json:"mixed"`
	Mismatches          []VersionMismatch `json:"mismatches"`
}

type FieldComparison struct {
	Key                 string         `json:"key"`
	Label               string         `json:"label"`
	Unit                string         `json:"unit,omitempty"`
	ProductRaw          string         `json:"productRaw"`
	BaselineRaw         string         `json:"baselineRaw"`
	ProductNormalized   string         `json:"productNormalized"`
	BaselineNormalized  string         `json:"baselineNormalized"`
	Status              string         `json:"status"`
	FieldDefinitionHash string         `json:"fieldDefinitionHash"`
	EvidenceHash        string         `json:"evidenceHash"`
	Warnings            []string       `json:"warnings,omitempty"`
	Candidate           *DiffCandidate `json:"candidate,omitempty"`
	Conflict            *Conflict      `json:"conflict,omitempty"`
	Conclusion          *Conclusion    `json:"conclusion,omitempty"`
}

type DiffSnapshot struct {
	ID               string            `json:"id"`
	Context          ComparisonContext `json:"context"`
	ComparisonKey    string            `json:"comparisonKey"`
	SpecVersionLabel string            `json:"specVersionLabel"`
	BaselineName     string            `json:"baselineName"`
	ProductName      string            `json:"productName"`
	BaselineRevision int               `json:"baselineRevision"`
	CreatedAt        string            `json:"createdAt"`
	ContentHash      string            `json:"contentHash"`
	Fields           []FieldComparison `json:"fields"`
}

type Conclusion struct {
	ID            string            `json:"id"`
	Context       ComparisonContext `json:"context"`
	FieldKey      string            `json:"fieldKey"`
	Verdict       string            `json:"verdict"`
	Note          string            `json:"note"`
	EvidenceHash  string            `json:"evidenceHash"`
	State         string            `json:"state"`
	ExpiredReason string            `json:"expiredReason,omitempty"`
	SupersededBy  string            `json:"supersededBy,omitempty"`
	CreatedAt     string            `json:"createdAt"`
	UpdatedAt     string            `json:"updatedAt"`
}

type Conflict struct {
	ID           string            `json:"id"`
	Context      ComparisonContext `json:"context"`
	FieldKey     string            `json:"fieldKey"`
	Description  string            `json:"description"`
	EvidenceHash string            `json:"evidenceHash"`
	State        string            `json:"state"`
	CreatedAt    string            `json:"createdAt"`
	UpdatedAt    string            `json:"updatedAt"`
	ResolvedAt   string            `json:"resolvedAt,omitempty"`
}

type SpecEvent struct {
	ID                   string   `json:"id"`
	Type                 string   `json:"type"`
	FromSpecVersionID    string   `json:"fromSpecVersionId"`
	ToSpecVersionID      string   `json:"toSpecVersionId"`
	At                   string   `json:"at"`
	AffectedFields       []string `json:"affectedFields"`
	ExpiredConclusionIDs []string `json:"expiredConclusionIds"`
	RestoredDiffIDs      []string `json:"restoredDiffIds"`
}

type Runtime struct {
	ActiveSpecVersionID string      `json:"activeSpecVersionId"`
	Events              []SpecEvent `json:"events"`
}

type Stats struct {
	Snapshots          int `json:"snapshots"`
	ActiveConclusions  int `json:"activeConclusions"`
	ExpiredConclusions int `json:"expiredConclusions"`
	OpenConflicts      int `json:"openConflicts"`
}

type Bootstrap struct {
	Source         string        `json:"source"`
	ActiveSpecID   string        `json:"activeSpecId"`
	Specs          []SpecVersion `json:"specs"`
	Products       []Product     `json:"products"`
	Baselines      []Baseline    `json:"baselines"`
	Runtime        Runtime       `json:"runtime"`
	Stats          Stats         `json:"stats"`
	CandidateCount int           `json:"candidateCount"`
}

type ComparisonResult struct {
	ID            string            `json:"id"`
	Context       ComparisonContext `json:"context"`
	ComparisonKey string            `json:"comparisonKey"`
	Status        string            `json:"status"`
	Reason        string            `json:"reason,omitempty"`
	Binding       VersionBinding    `json:"binding"`
	Fields        []FieldComparison `json:"fields"`
	Snapshot      *DiffSnapshot     `json:"snapshot,omitempty"`
	Restored      bool              `json:"restored"`
	RestoredEvent string            `json:"restoredEventId,omitempty"`
	GeneratedAt   string            `json:"generatedAt"`
}
