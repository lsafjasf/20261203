package refactor

import "time"

type Status string

const (
	StatusPlanned   Status = "planned"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
)

type StepStatus string

const (
	StepPending   StepStatus = "pending"
	StepRunning   StepStatus = "running"
	StepConfirmed StepStatus = "confirmed"
	StepFailed    StepStatus = "failed"
)

type Location struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Symbol string `json:"symbol"`
	Line   int    `json:"line"`
	Kind   string `json:"kind"`
}

type Caller struct {
	Location       Location `json:"location"`
	CallExpression string   `json:"callExpression"`
	Risk           string   `json:"risk"`
}

type TestCoverage struct {
	Path             string   `json:"path"`
	Name             string   `json:"name"`
	Cases            int      `json:"cases"`
	CoversTarget     bool     `json:"coversTarget"`
	CoveredLocations []string `json:"coveredLocations"`
}

type SharedModule struct {
	Path       string   `json:"path"`
	Symbol     string   `json:"symbol"`
	UsedBy     []string `json:"usedBy"`
	LocationID string   `json:"locationId"`
	Risk       string   `json:"risk"`
}

type Analysis struct {
	Callers           []Caller       `json:"callers"`
	TestCoverage      []TestCoverage `json:"testCoverage"`
	SharedModules     []SharedModule `json:"sharedModules"`
	ImpactedLocations []Location     `json:"impactedLocations"`
	CoveragePercent   int            `json:"coveragePercent"`
	Strategy          string         `json:"strategy"`
	Sources           []string       `json:"sources"`
	AnalyzedAt        time.Time      `json:"analyzedAt"`
}

type Recommendation struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Rationale string   `json:"rationale"`
	Priority  string   `json:"priority"`
	Affected  []string `json:"affected"`
	Source    string   `json:"source"`
}

type Verification struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Command   string `json:"command"`
	StepOrder int    `json:"stepOrder"`
	Source    string `json:"source"`
}

type Dependency struct {
	Module  string `json:"module"`
	Version string `json:"version"`
	LockRef string `json:"lockRef"`
}

type PlanStep struct {
	ID                    string     `json:"id"`
	Order                 int        `json:"order"`
	Title                 string     `json:"title"`
	Description           string     `json:"description"`
	Type                  string     `json:"type"`
	Status                StepStatus `json:"status"`
	AffectedLocationIDs   []string   `json:"affectedLocationIds"`
	RecomputedLocationIDs []string   `json:"recomputedLocationIds,omitempty"`
	VerificationIDs       []string   `json:"verificationIds,omitempty"`
	IdempotencyKey        string     `json:"idempotencyKey,omitempty"`
	LastCheckpointID      string     `json:"lastCheckpointId,omitempty"`
}

type Plan struct {
	ID               string           `json:"id"`
	Title            string           `json:"title"`
	Target           string           `json:"target"`
	Status           Status           `json:"status"`
	CreatedAt        time.Time        `json:"createdAt"`
	UpdatedAt        time.Time        `json:"updatedAt"`
	Analysis         Analysis         `json:"analysis"`
	Recommendations  []Recommendation `json:"recommendations"`
	ValidationOrder  []Verification   `json:"validationOrder"`
	Steps            []PlanStep       `json:"steps"`
	Dependencies     []Dependency     `json:"dependencies"`
	LastConfirmed    int              `json:"lastConfirmed"`
	CurrentStepID    string           `json:"currentStepId,omitempty"`
	LastCheckpointID string           `json:"lastCheckpointId,omitempty"`
	Attempt          int              `json:"attempt"`
}

type DependencySnapshot struct {
	ID        string       `json:"id"`
	PlanID    string       `json:"planId"`
	StepID    string       `json:"stepId"`
	CreatedAt time.Time    `json:"createdAt"`
	Entries   []Dependency `json:"entries"`
	Hash      string       `json:"hash"`
}

type VerificationTask struct {
	ID          string     `json:"id"`
	PlanID      string     `json:"planId"`
	StepID      string     `json:"stepId"`
	Name        string     `json:"name"`
	Kind        string     `json:"kind"`
	Command     string     `json:"command"`
	Status      string     `json:"status"`
	Output      string     `json:"output"`
	CreatedAt   time.Time  `json:"createdAt"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

type RollbackPoint struct {
	ID                   string            `json:"id"`
	PlanID               string            `json:"planId"`
	StepID               string            `json:"stepId"`
	Sequence             int               `json:"sequence"`
	CreatedAt            time.Time         `json:"createdAt"`
	Reason               string            `json:"reason"`
	Status               string            `json:"status"`
	DependencySnapshotID string            `json:"dependencySnapshotId"`
	ConfirmedStepIDs     []string          `json:"confirmedStepIds"`
	VerificationTaskIDs  []string          `json:"verificationTaskIds"`
	CodeRevisions        map[string]int    `json:"codeRevisions"`
	CodeHashes           map[string]string `json:"codeHashes"`
	PlanStatus           Status            `json:"planStatus"`
	LastConfirmed        int               `json:"lastConfirmed"`
	RestoredAt           *time.Time        `json:"restoredAt,omitempty"`
}

type IdempotencyRecord struct {
	Key         string    `json:"key"`
	PlanID      string    `json:"planId"`
	StepID      string    `json:"stepId"`
	Status      string    `json:"status"`
	Result      string    `json:"result"`
	Fingerprint string    `json:"fingerprint"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Event struct {
	ID        string    `json:"id"`
	PlanID    string    `json:"planId"`
	Type      string    `json:"type"`
	Message   string    `json:"message"`
	StepID    string    `json:"stepId,omitempty"`
	Level     string    `json:"level"`
	CreatedAt time.Time `json:"createdAt"`
}

type StepResult struct {
	StepID       string   `json:"stepId"`
	Status       string   `json:"status"`
	Skipped      bool     `json:"skipped"`
	Recomputed   []string `json:"recomputed,omitempty"`
	Idempotent   bool     `json:"idempotent,omitempty"`
	Verification string   `json:"verification,omitempty"`
	Message      string   `json:"message"`
}

type ExecutionResult struct {
	RunID            string       `json:"runId"`
	PlanID           string       `json:"planId"`
	Status           Status       `json:"status"`
	Steps            []StepResult `json:"steps"`
	ConfirmedReused  []string     `json:"confirmedReused"`
	FailedStepID     string       `json:"failedStepId,omitempty"`
	RollbackPointID  string       `json:"rollbackPointId,omitempty"`
	CheckpointStepID string       `json:"checkpointStepId,omitempty"`
	Message          string       `json:"message"`
	StartedAt        time.Time    `json:"startedAt"`
	CompletedAt      time.Time    `json:"completedAt"`
}

type SafetyCheck struct {
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Message string `json:"message"`
}

type SafetyReport struct {
	OK        bool          `json:"ok"`
	CheckedAt time.Time     `json:"checkedAt"`
	Checks    []SafetyCheck `json:"checks"`
}
