package domain

import "time"

// Privacy 表示字段的隐私级别，供角色脱敏使用。
type Privacy string

const (
	PrivacyPublic    Privacy = "public"
	PrivacyInternal  Privacy = "internal"  // 仅审核方可见
	PrivacySensitive Privacy = "sensitive" // 高敏字段
)

// RawSubmission 是用户的一次原始提交，可能存在同一身份多次提交。
type RawSubmission struct {
	SubmissionID  string            `json:"submissionId"`
	IdentityKey   string            `json:"identityKey"`
	SubmittedAt   time.Time         `json:"submittedAt"`
	SourceChannel string            `json:"sourceChannel"`
	Fields        map[string]string `json:"fields"`
	MaterialIDs   []string          `json:"materialIds"`
}

// Material 是一份补充证据材料。
type Material struct {
	MaterialID string    `json:"materialId"`
	Title      string    `json:"title"`
	Category   string    `json:"category"`
	UploadedBy string    `json:"uploadedBy"`
	UploadedAt time.Time `json:"uploadedAt"`
	Withdrawn  bool      `json:"withdrawn"`
	WithdrawAt time.Time `json:"withdrawAt,omitempty"`
	// WithdrawNote 记录撤回原因。
	WithdrawNote string `json:"withdrawNote,omitempty"`
}

// FieldState 是归并申请中某个字段的当前状态。
type FieldState struct {
	Key         string   `json:"key"`
	Values      []string `json:"values"` // 来自各次提交的去重值
	Conflicting bool     `json:"conflicting"`
	// Confirmed 为 true 表示该字段已经审核确认，补充材料不再覆盖它。
	Confirmed bool   `json:"confirmed"`
	Value     string `json:"value"` // 确认后的取值
	// Evidence 是支撑当前结论的材料 ID 列表。
	Evidence []string `json:"evidence,omitempty"`
	// SourceSubmissions 记录每个值来源的提交 ID，用于逐项对照。
	SourceSubmissions map[string]string `json:"sourceSubmissions,omitempty"`
}

// FieldHistory 记录字段层面的版本历史。
type FieldHistory struct {
	At       time.Time `json:"at"`
	Round    int       `json:"round"`
	Actor    string    `json:"actor"`
	Field    string    `json:"field"`
	Action   string    `json:"action"`
	Before   string    `json:"before,omitempty"`
	After    string    `json:"after,omitempty"`
	Note     string    `json:"note,omitempty"`
	Evidence []string  `json:"evidence,omitempty"`
}

// ReviewRound 表示一轮审核记录。
type ReviewRound struct {
	Round         int       `json:"round"`
	Reviewer      string    `json:"reviewer"`
	StartedAt     time.Time `json:"startedAt"`
	FinishedAt    time.Time `json:"finishedAt,omitempty"`
	Decision      string    `json:"decision"` // pending / approved / rejected / need_material
	Note          string    `json:"note,omitempty"`
	UpdatedFields []string  `json:"updatedFields,omitempty"`
}

// Conclusion 是一条字段审核结论，记录引用的材料，撤回时可级联失效。
type Conclusion struct {
	ID          string    `json:"id"`
	Field       string    `json:"field"`
	Round       int       `json:"round"`
	Reviewer    string    `json:"reviewer"`
	At          time.Time `json:"at"`
	Value       string    `json:"value"`
	Evidence    []string  `json:"evidence"`
	Stale       bool      `json:"stale"`
	StaleReason string    `json:"staleReason,omitempty"`
}

// MergedApplication 是按身份归并后的申请。
type MergedApplication struct {
	ApplicationID string         `json:"applicationId"`
	IdentityKey   string         `json:"identityKey"`
	SubmissionIDs []string       `json:"submissionIds"`
	FirstSubmitAt time.Time      `json:"firstSubmitAt"`
	LastSubmitAt  time.Time      `json:"lastSubmitAt"`
	Fields        []FieldState   `json:"fields"`
	Conclusions   []Conclusion   `json:"conclusions"`
	Rounds        []ReviewRound  `json:"rounds"`
	History       []FieldHistory `json:"history"`
	CurrentRound  int            `json:"currentRound"`
	Status        string         `json:"status"`
	Version       int            `json:"version"` // 乐观并发版本
}

// State 是持久化到 JSON 文件的全部数据。
type State struct {
	Submissions  []RawSubmission     `json:"submissions"`
	Materials    map[string]Material `json:"materials"`
	Applications []MergedApplication `json:"applications"`
}

// Insight 是本地 mock 提炼的待确认项与风险提示。
type Insight struct {
	Type     string `json:"type"`     // pending_item / risk
	Severity string `json:"severity"` // low / medium / high
	Field    string `json:"field,omitempty"`
	Message  string `json:"message"`
}
