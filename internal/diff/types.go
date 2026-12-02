package diff

type Direction string

const (
	DirectionRequest  Direction = "request"
	DirectionResponse Direction = "response"
)

type ChangeKind string

const (
	KindFieldRemoved  ChangeKind = "field_removed"
	KindFieldAdded    ChangeKind = "field_added"
	KindTypeChanged   ChangeKind = "type_changed"
	KindRequiredAdded ChangeKind = "required_added"
	KindMethodRemoved ChangeKind = "method_removed"
	KindMethodAdded   ChangeKind = "method_added"
	KindPathChanged   ChangeKind = "path_changed"
)

type FieldChange struct {
	Kind      ChangeKind `json:"kind"`
	Direction Direction  `json:"direction"`
	Field     string     `json:"field"`
	OldType   string     `json:"oldType,omitempty"`
	NewType   string     `json:"newType,omitempty"`
	Detail    string     `json:"detail"`
}

type MethodDiff struct {
	Method       string        `json:"method"`
	OldPath      string        `json:"oldPath,omitempty"`
	NewPath      string        `json:"newPath,omitempty"`
	Removed      bool          `json:"removed,omitempty"`
	Added        bool          `json:"added,omitempty"`
	FieldChanges []FieldChange `json:"fieldChanges"`
}

type BreakingChange struct {
	ID             string     `json:"id"`
	Fingerprint    string     `json:"fingerprint"`
	Service        string     `json:"service"`
	Method         string     `json:"method"`
	Kind           ChangeKind `json:"kind"`
	Direction      Direction  `json:"direction"`
	Field          string     `json:"field,omitempty"`
	Severity       string     `json:"severity"`
	Title          string     `json:"title"`
	Detail         string     `json:"detail"`
	IntroducedIn   string     `json:"introducedIn"`
	FixedIn        string     `json:"fixedIn"`
	AffectedFields []string   `json:"affectedFields"`
	MigrationSteps []string   `json:"migrationSteps"`
	Lifecycle      string     `json:"lifecycle"`
}

type Report struct {
	FromVersion  string           `json:"fromVersion"`
	ToVersion    string           `json:"toVersion"`
	MethodDiffs  []MethodDiff     `json:"methodDiffs"`
	Breaking     []BreakingChange `json:"breaking"`
	FieldChanges []FieldChange    `json:"fieldChanges"`
}

func breakingSeverity(kind ChangeKind) string {
	switch kind {
	case KindMethodRemoved, KindFieldRemoved, KindTypeChanged, KindRequiredAdded:
		return "high"
	case KindPathChanged:
		return "medium"
	default:
		return "low"
	}
}
