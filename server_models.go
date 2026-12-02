package main

import "time"

type FieldView struct {
	FieldDef
	Permitted     bool `json:"permitted"`
	SourceVersion int  `json:"sourceVersion"`
}

type FilterCard struct {
	ID                    string    `json:"id"`
	Title                 string    `json:"title"`
	Query                 string    `json:"query"`
	Status                string    `json:"status"`
	MatchedCount          int       `json:"matchedCount"`
	TotalCount            int       `json:"totalCount"`
	Percent               float64   `json:"percent"`
	InvalidConditionCount int       `json:"invalidConditionCount"`
	RecalculatedCount     int       `json:"recalculatedCount"`
	RunCount              int       `json:"runCount"`
	LatestExecutionID     string    `json:"latestExecutionId,omitempty"`
	UpdatedAt             time.Time `json:"updatedAt"`
}

type DemoControl struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Field       string `json:"field,omitempty"`
	Permission  string `json:"permission,omitempty"`
	Revoked     bool   `json:"revoked,omitempty"`
}

type BootstrapResponse struct {
	Viewer         Viewer        `json:"viewer"`
	Fields         []FieldView   `json:"fields"`
	TotalRecords   int           `json:"totalRecords"`
	SourceRevision int           `json:"sourceRevision"`
	State          RuntimeState  `json:"state"`
	Summary        string        `json:"summary"`
	Filters        []FilterCard  `json:"filters"`
	DemoControls   []DemoControl `json:"demoControls"`
	MockProvider   string        `json:"mockProvider"`
}

type FilterDetailResponse struct {
	Filter          SavedFilter      `json:"filter"`
	Snapshot        *Snapshot        `json:"snapshot"`
	Records         []map[string]any `json:"records"`
	Columns         []FieldDef       `json:"columns"`
	HiddenFields    []string         `json:"hiddenFields"`
	RemainingFields []FieldDef       `json:"remainingFields"`
}

type DemoMutationResponse struct {
	Report      ReconcileReport `json:"report"`
	State       RuntimeState    `json:"state"`
	ChangedRows int             `json:"changedRows,omitempty"`
	Message     string          `json:"message"`
}

type APIErrorEnvelope struct {
	Error APIErrorBody `json:"error"`
}

type APIErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
