package models

// SourceLink points back to the metric card or analysis conclusion that a
// briefing paragraph was generated from.
type SourceLink struct {
	Kind    string `json:"kind"` // "metric" | "conclusion" | "decision"
	ID      string `json:"id"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Version int    `json:"version"`         // source version captured at generation
	Stale   bool   `json:"stale,omitempty"` // computed: source moved past Version
}

// MetricCard is a selectable indicator card.
type MetricCard struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Value   float64 `json:"value"`
	Unit    string  `json:"unit"`
	Trend   string  `json:"trend"` // up | down | flat
	Target  float64 `json:"target"`
	Owner   string  `json:"owner"`
	URL     string  `json:"url"`
	Version int     `json:"version"`
}

// AnalysisConclusion is a selectable analysis conclusion.
type AnalysisConclusion struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Summary   string   `json:"summary"`
	MetricIDs []string `json:"metricIds"` // dependency: metrics it rests on
	Owner     string   `json:"owner"`
	URL       string   `json:"url"`
	Version   int      `json:"version"`
}

// DecisionItem is a decision candidate simulated by the local mock.
type DecisionItem struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Proposal      string   `json:"proposal"`
	Status        string   `json:"status"` // candidate | decided | rejected
	MetricIDs     []string `json:"metricIds"`
	ConclusionIDs []string `json:"conclusionIds"`
	Owner         string   `json:"owner"`
	URL           string   `json:"url"`
	Version       int      `json:"version"`
}

// Risk is a risk candidate simulated by the local mock.
type Risk struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Level         string   `json:"level"` // high | medium | low
	Description   string   `json:"description"`
	MetricIDs     []string `json:"metricIds"`
	ConclusionIDs []string `json:"conclusionIds"`
	Owner         string   `json:"owner"`
}

// SectionType enumerates the five paragraph kinds generated into a briefing.
const (
	SectionGoal     = "goal"
	SectionResult   = "result"
	SectionRisk     = "risk"
	SectionOwner    = "owner"
	SectionDecision = "decision"
)

// Section is one editable, orderable paragraph of a management briefing.
type Section struct {
	ID      string       `json:"id"`
	Type    string       `json:"type"`
	Title   string       `json:"title"`
	Content string       `json:"content"`
	Order   int          `json:"order"`
	Locked  bool         `json:"locked"`
	Sources []SourceLink `json:"sources"`
}

// Briefing is the aggregate persisted as a JSON file.
type Briefing struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	UpdatedAt string    `json:"updatedAt"`
	Sections  []Section `json:"sections"`
}

// GenerateRequest carries the cards and conclusions the user selected.
type GenerateRequest struct {
	MetricIDs     []string `json:"metricIds"`
	ConclusionIDs []string `json:"conclusionIds"`
}

// ReorderRequest reassigns paragraph order by section id.
type ReorderRequest struct {
	OrderedIDs []string `json:"orderedIds"`
}

// UpdateSectionRequest edits a paragraph; a nil content pointer means
// "do not change", so lock toggles can be sent alone.
type UpdateSectionRequest struct {
	Content *string `json:"content"`
	Title   *string `json:"title"`
	Locked  *bool   `json:"locked"`
}

// StaleReport describes which paragraphs are affected by an expired source.
type StaleReport struct {
	SourceKind       string   `json:"sourceKind"`
	SourceID         string   `json:"sourceId"`
	AffectedSections []string `json:"affectedSections"`
	Refreshed        []string `json:"refreshed"`
	SkippedLocked    []string `json:"skippedLocked"`
}
