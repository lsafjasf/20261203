package retro

const (
	SchemaVersion = 1

	ReviewDraft    = "draft"
	ReviewApproved = "approved"
	ReviewReopened = "reopened"

	EvidenceActive = "active"
	EvidenceStale  = "stale"
)

type Review struct {
	Status            string   `json:"status"`
	ApprovedBy        string   `json:"approvedBy,omitempty"`
	ApprovedAt        string   `json:"approvedAt,omitempty"`
	ApprovalNote      string   `json:"approvalNote,omitempty"`
	ReopenedAt        string   `json:"reopenedAt,omitempty"`
	ReopenReason      string   `json:"reopenReason,omitempty"`
	ReopenEvidenceIDs []string `json:"reopenEvidenceIds,omitempty"`
}

type TimelineEvent struct {
	ID          string   `json:"id"`
	OccurredAt  string   `json:"occurredAt"`
	Title       string   `json:"title"`
	Detail      string   `json:"detail"`
	EvidenceIDs []string `json:"evidenceIds"`
	Version     int      `json:"version"`
	Review      Review   `json:"review"`
}

type Hypothesis struct {
	ID                     string   `json:"id"`
	Statement              string   `json:"statement"`
	Confidence             string   `json:"confidence"`
	SupportingEvidenceIDs  []string `json:"supportingEvidenceIds"`
	ConflictingEvidenceIDs []string `json:"conflictingEvidenceIds"`
	Version                int      `json:"version"`
	Review                 Review   `json:"review"`
}

type Evidence struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Detail        string   `json:"detail"`
	Source        string   `json:"source"`
	SourceVersion int      `json:"sourceVersion"`
	ObservedAt    string   `json:"observedAt"`
	RecordedAt    string   `json:"recordedAt"`
	Supports      []string `json:"supports"`
	Contradicts   []string `json:"contradicts"`
	TimelineRefs  []string `json:"timelineRefs"`
	AffectedNodes []string `json:"affectedNodes"`
	Status        string   `json:"status"`
	Version       int      `json:"version"`
}

type OwnerAssignment struct {
	ID         string `json:"id"`
	TargetKind string `json:"targetKind"`
	TargetID   string `json:"targetId"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	UpdatedAt  string `json:"updatedAt"`
	Version    int    `json:"version"`
	Review     Review `json:"review"`
}

type ActionItem struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Detail       string `json:"detail"`
	Owner        string `json:"owner"`
	DueDate      string `json:"dueDate"`
	Status       string `json:"status"`
	HypothesisID string `json:"hypothesisId,omitempty"`
	CreatedAt    string `json:"createdAt"`
	Version      int    `json:"version"`
	Review       Review `json:"review"`
}

type SourceClaim struct {
	Source        string   `json:"source"`
	Version       int      `json:"version"`
	AffectedNodes []string `json:"affectedNodes"`
	EvidenceID    string   `json:"evidenceId"`
	UpdatedAt     string   `json:"updatedAt"`
}

type AffectedNode struct {
	NodeID         string         `json:"nodeId"`
	Label          string         `json:"label"`
	Depth          int            `json:"depth"`
	Sources        []string       `json:"sources"`
	SourceVersions map[string]int `json:"sourceVersions"`
}

type ServiceNode struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Dependency struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type ApprovalRecord struct {
	ID              string            `json:"id"`
	TargetKind      string            `json:"targetKind"`
	TargetID        string            `json:"targetId"`
	TargetLabel     string            `json:"targetLabel"`
	ApprovedBy      string            `json:"approvedBy"`
	ApprovedAt      string            `json:"approvedAt"`
	ItemVersion     int               `json:"itemVersion"`
	ContentHash     string            `json:"contentHash"`
	ContentSnapshot map[string]string `json:"contentSnapshot"`
	Note            string            `json:"note,omitempty"`
}

type ReopenRecord struct {
	ID            string `json:"id"`
	TargetKind    string `json:"targetKind"`
	TargetID      string `json:"targetId"`
	Reason        string `json:"reason"`
	EvidenceID    string `json:"evidenceId,omitempty"`
	ReopenedAt    string `json:"reopenedAt"`
	PreviousState string `json:"previousState"`
}

type MockAction struct {
	Title          string `json:"title"`
	Detail         string `json:"detail"`
	SuggestedOwner string `json:"suggestedOwner"`
	Priority       string `json:"priority"`
	HypothesisID   string `json:"hypothesisId,omitempty"`
}

type MockSummary struct {
	Source           string       `json:"source"`
	GeneratedAt      string       `json:"generatedAt"`
	Summary          string       `json:"summary"`
	Highlights       []string     `json:"highlights"`
	SuggestedActions []MockAction `json:"suggestedActions"`
}

type Incident struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Severity    string `json:"severity"`
	Status      string `json:"status"`
	StartedAt   string `json:"startedAt"`
	Summary     string `json:"summary"`
	ReviewOwner string `json:"reviewOwner"`
}

type State struct {
	SchemaVersion int               `json:"schemaVersion"`
	Revision      int64             `json:"revision"`
	Incident      Incident          `json:"incident"`
	Timeline      []TimelineEvent   `json:"timeline"`
	Hypotheses    []Hypothesis      `json:"hypotheses"`
	Evidence      []Evidence        `json:"evidence"`
	Owners        []OwnerAssignment `json:"owners"`
	Actions       []ActionItem      `json:"actions"`
	Services      []ServiceNode     `json:"services"`
	Dependencies  []Dependency      `json:"dependencies"`
	SourceClaims  []SourceClaim     `json:"sourceClaims"`
	AffectedNodes []AffectedNode    `json:"affectedNodes"`
	Approvals     []ApprovalRecord  `json:"approvals"`
	ReopenLog     []ReopenRecord    `json:"reopenLog"`
	Mock          *MockSummary      `json:"mock,omitempty"`
	UpdatedAt     string            `json:"updatedAt"`
}

type FieldConflict struct {
	Field     string `json:"field"`
	Submitted any    `json:"submitted"`
	Current   any    `json:"current"`
	Reason    string `json:"reason"`
}

type Conflict struct {
	Kind   string          `json:"kind"`
	ID     string          `json:"id"`
	Label  string          `json:"label"`
	Fields []FieldConflict `json:"fields"`
}

type ConflictError struct {
	Conflicts []Conflict `json:"conflicts"`
}

func (e *ConflictError) Error() string {
	if len(e.Conflicts) == 0 {
		return "conflicting update"
	}
	return "conflicting update for " + e.Conflicts[0].Kind + " " + e.Conflicts[0].ID
}

type ValidationError struct {
	Message string `json:"message"`
}

func (e *ValidationError) Error() string { return e.Message }

type NotFoundError struct {
	Kind string
	ID   string
}

func (e *NotFoundError) Error() string { return e.Kind + " " + e.ID + " not found" }
