package gen

// FieldBound defines the boundary definition of a contract field.
type FieldBound struct {
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Enum    []string `json:"enum,omitempty"`
	Pattern string   `json:"pattern,omitempty"`
}

// ContractField is one field of an interface contract.
type ContractField struct {
	Name     string     `json:"name"`
	Type     string     `json:"type"` // string | number | boolean
	Required bool       `json:"required"`
	Bound    FieldBound `json:"bound,omitempty"`
}

// Contract is an interface contract bound to a repo test framework version.
type Contract struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Method           string          `json:"method"`
	Path             string          `json:"path"`
	Framework        string          `json:"framework"`        // e.g. "go test"
	FrameworkVersion string          `json:"frameworkVersion"` // e.g. "go1.24"
	Fields           []ContractField `json:"fields"`
	// MockFlaky simulates an unstable local mock: boundary candidates fail
	// on first generation attempt and must be retried.
	MockFlaky bool `json:"mockFlaky,omitempty"`
}

// Case status values.
const (
	StatusActive = "active"
	StatusStale  = "stale"  // contract snapshot changed after generation
	StatusFailed = "failed" // generation attempt failed, retryable
)

// Case source values.
const (
	SourceNormal    = "mock:normal"
	SourceException = "mock:exception"
	SourceBoundary  = "mock:boundary"
	SourceManual    = "manual"
)

// TestCase is a generated or manually written test case.
type TestCase struct {
	ID               string   `json:"id"`
	ContractID       string   `json:"contractId"`
	ContractSnapshot string   `json:"contractSnapshot"` // snapshot hash at generation time
	Source           string   `json:"source"`
	Title            string   `json:"title"`
	Assertions       []string `json:"assertions"`
	FieldsCovered    []string `json:"fieldsCovered"`
	Status           string   `json:"status"`
	ManualEdited     bool     `json:"manualEdited"` // reruns must never overwrite
	Attempts         int      `json:"attempts"`
	LastError        string   `json:"lastError,omitempty"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        string   `json:"updatedAt"`
}

// FieldCoverage reports per-field coverage of one contract.
type FieldCoverage struct {
	Field   string `json:"field"`
	Covered bool   `json:"covered"`
}

// ContractCoverage is the coverage view of one contract. Uncovered fields
// are never counted as passed.
type ContractCoverage struct {
	ContractID     string          `json:"contractId"`
	Framework      string          `json:"framework"`
	FrameworkVer   string          `json:"frameworkVersion"`
	Snapshot       string          `json:"snapshot"`
	Fields         []FieldCoverage `json:"fields"`
	CoveredCount   int             `json:"coveredCount"`
	TotalCount     int             `json:"totalCount"`
	FullyCovered   bool            `json:"fullyCovered"`
	ActiveCases    int             `json:"activeCases"`
	StaleCases     int             `json:"staleCases"`
	FailedCases    int             `json:"failedCases"`
	DedupedLastRun int             `json:"dedupedLastRun"`
}
