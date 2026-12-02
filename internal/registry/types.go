package registry

import "time"

const (
	StatusOpen          = "open"
	StatusFalsePositive = "false_positive"
	StatusResolved      = "resolved"
	StatusStale         = "stale"
)

const (
	LifecycleOpen       = "open"
	LifecycleAnnounced  = "announced"
	LifecycleDeprecated = "deprecated"
	LifecycleSunset     = "sunset"
)

// Judgment 是纯人工判断，键为破坏性变更稳定指纹。
// 扫描器只读取、从不写入该结构，因此重扫无法覆盖人工结论。
type Judgment struct {
	Fingerprint   string    `json:"fingerprint"`
	FalsePositive bool      `json:"falsePositive"`
	ResidualRisk  string    `json:"residualRisk"`
	Note          string    `json:"note"`
	ReviewedBy    string    `json:"reviewedBy"`
	ReviewedAt    time.Time `json:"reviewedAt"`
}

type Impact struct {
	ID            string     `json:"id"`
	CallerID      string     `json:"callerId"`
	Fingerprint   string     `json:"fingerprint"`
	ChangeID      string     `json:"changeId"`
	Method        string     `json:"method"`
	Kind          string     `json:"kind"`
	Field         string     `json:"field,omitempty"`
	Severity      string     `json:"severity"`
	Title         string     `json:"title"`
	Detail        string     `json:"detail"`
	IntroducedIn  string     `json:"introducedIn"`
	FixedIn       string     `json:"fixedIn"`
	Status        string     `json:"status"`
	ResolvedAt    *time.Time `json:"resolvedAt,omitempty"`
	ResolveReason string     `json:"resolveReason,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

type Caller struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Team           string    `json:"team"`
	CurrentVersion string    `json:"currentVersion"`
	RegisteredAt   time.Time `json:"registeredAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type LifecycleState struct {
	Fingerprint string    `json:"fingerprint"`
	Lifecycle   string    `json:"lifecycle"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Registry struct {
	Revision        int64                      `json:"revision"`
	UpdatedAt       time.Time                  `json:"updatedAt"`
	Callers         map[string]*Caller         `json:"callers"`
	Impacts         map[string]*Impact         `json:"impacts"`
	Judgments       map[string]*Judgment       `json:"judgments"`
	ChangeLifecycle map[string]*LifecycleState `json:"changeLifecycle"`
	// ChangeIndex 保存最近一次扫描已知的指纹集合，用于识别过期影响。
	ChangeIndex map[string]ChangeMeta `json:"changeIndex"`
}

type ChangeMeta struct {
	ChangeID     string `json:"changeId"`
	IntroducedIn string `json:"introducedIn"`
	FixedIn      string `json:"fixedIn"`
}

func newRegistry() *Registry {
	return &Registry{
		Callers:         map[string]*Caller{},
		Impacts:         map[string]*Impact{},
		Judgments:       map[string]*Judgment{},
		ChangeLifecycle: map[string]*LifecycleState{},
		ChangeIndex:     map[string]ChangeMeta{},
	}
}
