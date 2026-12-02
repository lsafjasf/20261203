package main

// 本文件定义例外申请工作台的全部领域类型。
// 政策引用、复审条件、mock 替代方案均来自 data/ 下的 JSON 文件。

// ClauseRef 是制度条款引用。
type ClauseRef struct {
	Clause string `json:"clause"`
	Text   string `json:"text"`
}

// PolicyVersion 是一个制度版本及其生效期。
type PolicyVersion struct {
	ID                    string      `json:"id"`
	Code                  string      `json:"code"`
	Title                 string      `json:"title"`
	Version               string      `json:"version"`
	Revision              int         `json:"revision"`
	Status                string      `json:"status"` // active | scheduled | superseded
	EffectiveFrom         string      `json:"effectiveFrom"`
	EffectiveTo           string      `json:"effectiveTo"`
	ExceptionValidityDays int         `json:"exceptionValidityDays"` // 审批有效期：批准后例外有效天数
	ChangeNote            string      `json:"changeNote,omitempty"`
	ClauseReferences      []ClauseRef `json:"clauseReferences"`
	ApprovalAuthorityID   string      `json:"approvalAuthorityId"`
}

// ApprovalAuthority 描述审批权限主体与层级。
type ApprovalAuthority struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Code         string   `json:"code"`
	ApproverRole string   `json:"approverRole"`
	Levels       []string `json:"levels"`
	Status       string   `json:"status"` // active | retired
	ValidFrom    string   `json:"validFrom"`
	ValidTo      string   `json:"validTo"`
	Description  string   `json:"description"`
}

// CurrentRegistry 指向当前生效的制度版本与审批权限。
type CurrentRegistry struct {
	PolicyID            string `json:"policyId"`
	PolicyVersion       string `json:"policyVersion"`
	ApprovalAuthorityID string `json:"approvalAuthorityId"`
}

// PoliciesFile 对应 data/policies.json（政策引用）。
type PoliciesFile struct {
	Current             CurrentRegistry     `json:"current"`
	Policies            []PolicyVersion     `json:"policies"`
	ApprovalAuthorities []ApprovalAuthority `json:"approvalAuthorities"`
}

// ReviewCondition 是写入 data/review_conditions.json 的复审触发条件。
type ReviewCondition struct {
	ID           string   `json:"id"`
	Trigger      string   `json:"trigger"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	AppliesTo    []string `json:"appliesTo"`
	Action       string   `json:"action"`
	Enabled      bool     `json:"enabled"`
	Metric       string   `json:"metric,omitempty"`
	Threshold    *float64 `json:"threshold,omitempty"`
	IntervalDays int      `json:"intervalDays,omitempty"`
}

// ReviewConditionsFile 对应 data/review_conditions.json。
type ReviewConditionsFile struct {
	Conditions []ReviewCondition `json:"conditions"`
}

// Topic 是例外申请的业务主题，前端下拉与 mock 方案键共用。
type Topic struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Impact 是本地 mock 给出的影响说明。
type Impact struct {
	Compliance string `json:"compliance"`
	RiskLevel  string `json:"riskLevel"`
	Cost       string `json:"cost"`
	Schedule   string `json:"schedule"`
}

// Alternative 是本地 mock 模拟的替代方案。
type Alternative struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Summary     string `json:"summary"`
	Feasibility string `json:"feasibility"` // high | medium | low
	Recommended bool   `json:"recommended"`
	Impact      Impact `json:"impact"`
}

// AlternativeSet 是某制度版本 + 主题下的一组替代方案。
type AlternativeSet struct {
	PolicyID      string        `json:"policyId"`
	PolicyVersion string        `json:"policyVersion"`
	Topic         string        `json:"topic"`
	ImpactNote    string        `json:"impactNote"`
	Alternatives  []Alternative `json:"alternatives"`
}

// MockAlternativesFile 对应 data/mock_alternatives.json。
type MockAlternativesFile struct {
	Topics []Topic          `json:"topics"`
	Sets   []AlternativeSet `json:"sets"`
}

// RefSnapshot 是制度版本 + 生效期 + 审批权限 + 审批有效期的不可变引用快照。
// 草稿创建时继承；政策/权限变化只使草稿失效并重算，OriginalRef 永不被覆盖。
type RefSnapshot struct {
	PolicyID              string   `json:"policyId"`
	PolicyCode            string   `json:"policyCode"`
	PolicyTitle           string   `json:"policyTitle"`
	PolicyVersion         string   `json:"policyVersion"`
	EffectiveFrom         string   `json:"effectiveFrom"`
	EffectiveTo           string   `json:"effectiveTo"`
	ExceptionValidityDays int      `json:"exceptionValidityDays"`
	Clause                string   `json:"clause,omitempty"`
	AuthorityID           string   `json:"authorityId"`
	AuthorityName         string   `json:"authorityName"`
	AuthorityCode         string   `json:"authorityCode"`
	ApproverRole          string   `json:"approverRole"`
	AuthorityLevels       []string `json:"authorityLevels"`
	AuthorityValidFrom    string   `json:"authorityValidFrom"`
	AuthorityValidTo      string   `json:"authorityValidTo"`
	SnapshotAt            string   `json:"snapshotAt"`
}

// HistoryEvent 记录实体生命周期事件。
type HistoryEvent struct {
	ID      string `json:"id"`
	At      string `json:"at"`
	Type    string `json:"type"`
	Message string `json:"message"`
	Actor   string `json:"actor,omitempty"`
}

// Draft 是例外草稿。Status: draft | stale | rebased | submitted。
type Draft struct {
	ID                string         `json:"id"`
	Title             string         `json:"title"`
	Applicant         string         `json:"applicant"`
	Department        string         `json:"department"`
	Topic             string         `json:"topic"`
	Reason            string         `json:"reason"`
	Scope             string         `json:"scope"`
	Clause            string         `json:"clause"`
	OriginalRef       RefSnapshot    `json:"originalRef"` // 原引用，保留不变
	Ref               RefSnapshot    `json:"ref"`         // 当前工作引用
	SuggestedRef      *RefSnapshot   `json:"suggestedRef,omitempty"`
	ValidityDays      int            `json:"validityDays"` // 继承的审批有效期（天）
	PlannedValidUntil string         `json:"plannedValidUntil"`
	Alternatives      []Alternative  `json:"alternatives"`
	ImpactNote        string         `json:"impactNote"`
	MockSource        string         `json:"mockSource"`
	Status            string         `json:"status"`
	StaleReasons      []string       `json:"staleReasons,omitempty"`
	RecomputedAt      string         `json:"recomputedAt,omitempty"`
	RebasedAt         string         `json:"rebasedAt,omitempty"`
	ApplicationID     string         `json:"applicationId,omitempty"`
	History           []HistoryEvent `json:"history"`
	CreatedAt         string         `json:"createdAt"`
	UpdatedAt         string         `json:"updatedAt"`
}

// Application 是提交后的例外申请，必须携带制度版本与生效期引用。
// Status: submitted | approved | rejected。
type Application struct {
	ID              string         `json:"id"`
	DraftID         string         `json:"draftId"`
	Title           string         `json:"title"`
	Applicant       string         `json:"applicant"`
	Department      string         `json:"department"`
	Topic           string         `json:"topic"`
	Reason          string         `json:"reason"`
	Scope           string         `json:"scope"`
	PolicyReference RefSnapshot    `json:"policyReference"`
	ValidityDays    int            `json:"validityDays"`
	Status          string         `json:"status"`
	ReferenceStale  bool           `json:"referenceStale"`
	StaleReasons    []string       `json:"staleReasons,omitempty"`
	SubmittedAt     string         `json:"submittedAt"`
	DecisionAt      string         `json:"decisionAt,omitempty"`
	Approver        string         `json:"approver,omitempty"`
	DecisionComment string         `json:"decisionComment,omitempty"`
	ExceptionID     string         `json:"exceptionId,omitempty"`
	History         []HistoryEvent `json:"history"`
}

// ReviewCase 是审批通过后由条件变化触发的复审任务。
// Status: open | approved | rejected。
type ReviewCase struct {
	ID            string         `json:"id"`
	ExceptionID   string         `json:"exceptionId"`
	ApplicationID string         `json:"applicationId"`
	Trigger       string         `json:"trigger"`
	ConditionID   string         `json:"conditionId"`
	ConditionName string         `json:"conditionName"`
	Reason        string         `json:"reason"`
	EventPayload  map[string]any `json:"eventPayload,omitempty"`
	ReviewRef     *RefSnapshot   `json:"reviewRef,omitempty"` // 复审时依据的当前引用
	Status        string         `json:"status"`
	CreatedAt     string         `json:"createdAt"`
	ResolvedAt    string         `json:"resolvedAt,omitempty"`
	Approver      string         `json:"approver,omitempty"`
	Comment       string         `json:"comment,omitempty"`
	NewValidUntil string         `json:"newValidUntil,omitempty"`
}

// Exception 是审批通过后生效的例外。Status: active | re_review | revoked | expired。
type Exception struct {
	ID              string         `json:"id"`
	ApplicationID   string         `json:"applicationId"`
	DraftID         string         `json:"draftId"`
	Title           string         `json:"title"`
	Applicant       string         `json:"applicant"`
	Department      string         `json:"department"`
	Topic           string         `json:"topic"`
	PolicyReference RefSnapshot    `json:"policyReference"`
	ValidityDays    int            `json:"validityDays"`
	ValidFrom       string         `json:"validFrom"`
	ValidUntil      string         `json:"validUntil"`
	Status          string         `json:"status"`
	ReviewIDs       []string       `json:"reviewIds"`
	History         []HistoryEvent `json:"history"`
	CreatedAt       string         `json:"createdAt"`
	UpdatedAt       string         `json:"updatedAt"`
	LastReviewAt    string         `json:"lastReviewAt,omitempty"`
}

// AuditEvent 是全局审计流水。
type AuditEvent struct {
	ID      string         `json:"id"`
	At      string         `json:"at"`
	Kind    string         `json:"kind"`
	Message string         `json:"message"`
	Detail  map[string]any `json:"detail,omitempty"`
}

// State 是持久化到 data/state.json 的运行时状态。
type State struct {
	Registry     CurrentRegistry   `json:"registry"`
	PolicyStatus map[string]string `json:"policyStatus,omitempty"` // key: policyID@version -> active|superseded
	Drafts       []*Draft          `json:"drafts"`
	Applications []*Application    `json:"applications"`
	Exceptions   []*Exception      `json:"exceptions"`
	Reviews      []*ReviewCase     `json:"reviews"`
	Events       []AuditEvent      `json:"events"`
	Seq          int               `json:"seq"`
}
