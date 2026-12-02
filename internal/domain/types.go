package domain

// Cents 以人民币分（整数）表示金额，避免浮点误差。
type Cents int64

func (c Cents) Yuan() float64 { return float64(c) / 100 }

const (
	StatusPending   = "pending"
	StatusApproved  = "approved"
	StatusRejected  = "rejected"
	StatusWithdrawn = "withdrawn"
	StatusBlocked   = "blocked"
)

const (
	PathActive      = "active"
	PathInvalidated = "invalidated"
)

const (
	StepPending  = "pending"
	StepApproved = "approved"
	StepRejected = "rejected"
)

const (
	ReservationHeld      = "held"
	ReservationCommitted = "committed"
	ReservationReleased  = "released"
)

const (
	DecisionApprove = "approve"
	DecisionReject  = "reject"
)

const (
	RiskLow    = "low"
	RiskMedium = "medium"
	RiskHigh   = "high"
)

// BudgetVersion 预算的一个版本；采购申请提交时绑定具体版本。
type BudgetVersion struct {
	ID         string `json:"id"`
	BudgetID   string `json:"budget_id"`
	Name       string `json:"name"`
	Period     string `json:"period"`
	Version    int    `json:"version"`
	TotalCents Cents  `json:"total_cents"`
	Currency   string `json:"currency"`
	Active     bool   `json:"active"`
	Note       string `json:"note,omitempty"`
	CreatedAt  string `json:"created_at"`
}

// CatalogItem 物品目录中的当前价格与本地 mock 市场参考价。
type CatalogItem struct {
	SKU            string `json:"sku"`
	Name           string `json:"name"`
	Category       string `json:"category"`
	Unit           string `json:"unit"`
	PriceCents     Cents  `json:"price_cents"`
	MarketRefCents Cents  `json:"market_ref_cents"`
	Active         bool   `json:"active"`
}

type Role struct {
	Role  string `json:"role"`
	Label string `json:"label"`
	Order int    `json:"order"`
}

type Person struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Department string `json:"department"`
	Kind       string `json:"kind"`
}

// RosterFile 对应 approvers.json：角色定义、人员与角色-审批人映射。
type RosterFile struct {
	Roles       []Role            `json:"roles"`
	People      []Person          `json:"people"`
	Assignments map[string]string `json:"assignments"`
}

type LineItem struct {
	SKU            string `json:"sku"`
	Name           string `json:"name"`
	Category       string `json:"category"`
	Unit           string `json:"unit"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents Cents  `json:"unit_price_cents"`
	LineTotalCents Cents  `json:"line_total_cents"`
}

// CatalogSnapshot 提交瞬间的目录价格快照，之后目录调价不影响本单。
type CatalogSnapshot struct {
	SnapshotID string     `json:"snapshot_id"`
	TakenAt    string     `json:"taken_at"`
	Items      []LineItem `json:"items"`
	TotalCents Cents      `json:"total_cents"`
}

type RiskFlag struct {
	SKU                string `json:"sku"`
	Name               string `json:"name"`
	Level              string `json:"level"`
	Reason             string `json:"reason"`
	SnapshotPriceCents Cents  `json:"snapshot_price_cents"`
	MarketRefCents     Cents  `json:"market_ref_cents"`
	DriftBPS           int    `json:"drift_bps"`
}

// PathStep 路径中的一个审批环节；审批人在路径生成时按当时名册解析。
type PathStep struct {
	Seq          int    `json:"seq"`
	Role         string `json:"role"`
	RoleLabel    string `json:"role_label"`
	ApproverID   string `json:"approver_id"`
	ApproverName string `json:"approver_name"`
	Status       string `json:"status"`
	OpinionID    string `json:"opinion_id,omitempty"`
}

// PathRevision 路径修订轮次。预算/审批人变化后旧轮次标记 invalidated，
// 新轮次重新计算；旧轮次上的意见作为不可改写历史保留。
type PathRevision struct {
	Revision         int        `json:"revision"`
	CandidateID      string     `json:"candidate_id"`
	CandidateName    string     `json:"candidate_name"`
	MatchReasons     []string   `json:"match_reasons"`
	BudgetVersionID  string     `json:"budget_version_id"`
	Status           string     `json:"status"`
	CreatedAt        string     `json:"created_at"`
	InvalidatedAt    string     `json:"invalidated_at,omitempty"`
	InvalidateReason string     `json:"invalidate_reason,omitempty"`
	Steps            []PathStep `json:"steps"`
}

// Opinion 审批意见，只追加、不提供修改/删除接口。
type Opinion struct {
	ID            string `json:"id"`
	RequisitionID string `json:"requisition_id"`
	Revision      int    `json:"revision"`
	Seq           int    `json:"seq"`
	Role          string `json:"role"`
	ApproverID    string `json:"approver_id"`
	ApproverName  string `json:"approver_name"`
	Decision      string `json:"decision"`
	Comment       string `json:"comment"`
	CreatedAt     string `json:"created_at"`
}

// Reservation 预算额度预留记录；held -> committed/released。
type Reservation struct {
	ID              string `json:"id"`
	RequisitionID   string `json:"requisition_id"`
	BudgetVersionID string `json:"budget_version_id"`
	AmountCents     Cents  `json:"amount_cents"`
	Status          string `json:"status"`
	Reason          string `json:"reason"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
	ReleasedAt      string `json:"released_at,omitempty"`
}

type Requisition struct {
	ID              string          `json:"id"`
	Title           string          `json:"title"`
	ApplicantID     string          `json:"applicant_id"`
	ApplicantName   string          `json:"applicant_name"`
	Department      string          `json:"department"`
	BudgetID        string          `json:"budget_id"`
	BudgetVersionID string          `json:"budget_version_id"`
	Snapshot        CatalogSnapshot `json:"catalog_snapshot"`
	RiskFlags       []RiskFlag      `json:"risk_flags"`
	CandidateID     string          `json:"candidate_id"`
	Paths           []PathRevision  `json:"paths"`
	ActiveRevision  int             `json:"active_revision"`
	Status          string          `json:"status"`
	StatusReason    string          `json:"status_reason,omitempty"`
	CreatedAt       string          `json:"created_at"`
	UpdatedAt       string          `json:"updated_at"`
	SubmittedAt     string          `json:"submitted_at"`
}

// Event 审计事件，记录提交、审批、撤回、预算/审批人变更与路径重算。
type Event struct {
	ID            string `json:"id"`
	At            string `json:"at"`
	Type          string `json:"type"`
	RequisitionID string `json:"requisition_id,omitempty"`
	Message       string `json:"message"`
}
