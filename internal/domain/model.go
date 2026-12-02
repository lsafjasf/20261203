package domain

import "time"

// AssignmentStatus 条款分派路径的状态。
type AssignmentStatus string

const (
	StatusAuto      AssignmentStatus = "auto"      // 系统自动分派，尚未确认
	StatusConfirmed AssignmentStatus = "confirmed" // 已确认，容量变化不再重算
	StatusManual    AssignmentStatus = "manual"    // 人工改派，解析与容量变化均不覆盖
	StatusBlocked   AssignmentStatus = "blocked"   // 无可用审阅人，等待人工处理
)

// RiskLevel 截止风险等级。
type RiskLevel string

const (
	RiskLow    RiskLevel = "low"
	RiskMedium RiskLevel = "medium"
	RiskHigh   RiskLevel = "high"
)

// Clause 合同条款。Version 为条款版本，决定可审阅人的版本匹配。
type Clause struct {
	ID         string    `json:"id"`
	ContractID string    `json:"contractId"`
	Title      string    `json:"title"`
	Text       string    `json:"text"`
	Category   string    `json:"category"`
	Version    string    `json:"version"`
	DueDate    time.Time `json:"dueDate"`
	Revision   int       `json:"revision"`
}

// Contract 合同及其条款。
type Contract struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	ParsedAt time.Time `json:"parsedAt"`
	Clauses  []Clause  `json:"clauses"`
}

// Reviewer 审阅人。ClauseVersions 为该审阅人有资质处理的条款版本集合。
type Reviewer struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	ClauseVersions []string `json:"clauseVersions"`
	Capacity       int      `json:"capacity"` // 同时可承担的未确认+已确认分派上限
	Specialties    []string `json:"specialties"`
}

// Assignment 单条条款的分派路径。
type Assignment struct {
	ClauseID    string           `json:"clauseId"`
	ContractID  string           `json:"contractId"`
	ReviewerID  string           `json:"reviewerId"` // 空串表示 Blocked
	Status      AssignmentStatus `json:"status"`
	AssignedAt  time.Time        `json:"assignedAt"`
	UpdatedAt   time.Time        `json:"updatedAt"`
	Reason      string           `json:"reason"`
	ReassignSeq int              `json:"reassignSeq"` // 人工改派次数
}

// ReassignmentRecord 人工改派审计记录，持久化到 JSON 文件。
type ReassignmentRecord struct {
	ID         string    `json:"id"`
	ClauseID   string    `json:"clauseId"`
	ContractID string    `json:"contractId"`
	FromUserID string    `json:"fromUserId"`
	ToUserID   string    `json:"toUserId"`
	Operator   string    `json:"operator"`
	Note       string    `json:"note"`
	CreatedAt  time.Time `json:"createdAt"`
}

// ReviewOpinion 审阅人对条款提交的审阅意见。
type ReviewOpinion struct {
	ID         string    `json:"id"`
	ClauseID   string    `json:"clauseId"`
	ContractID string    `json:"contractId"`
	ReviewerID string    `json:"reviewerId"`
	Content    string    `json:"content"`
	Revision   int       `json:"revision"` // 提交时条款的版本号，防止旧版本意见错位
	CreatedAt  time.Time `json:"createdAt"`
}

// LoadSnapshot 某时刻全体审阅人的负载快照。
type LoadSnapshot struct {
	ID        string         `json:"id"`
	Reason    string         `json:"reason"` // 触发原因，如 capacity-change / dispatch
	TakenAt   time.Time      `json:"takenAt"`
	Reviewers []ReviewerLoad `json:"reviewers"`
}

// ReviewerLoad 单个审阅人的负载明细。
type ReviewerLoad struct {
	ReviewerID     string `json:"reviewerId"`
	Name           string `json:"name"`
	Capacity       int    `json:"capacity"`
	AutoCount      int    `json:"autoCount"`
	ConfirmedCount int    `json:"confirmedCount"`
	ManualCount    int    `json:"manualCount"`
	TotalAssigned  int    `json:"totalAssigned"`
	Spare          int    `json:"spare"`
}

// RiskBasis 单条条款/合同的截止风险及计算依据。
type RiskBasis struct {
	ClauseID      string    `json:"clauseId"`
	ContractID    string    `json:"contractId"`
	Score         int       `json:"score"` // 0-100，越大越紧迫
	Level         RiskLevel `json:"level"`
	DueDate       time.Time `json:"dueDate"`
	DaysRemaining int       `json:"daysRemaining"`
	Factors       []string  `json:"factors"` // 可解释的风险依据
	ComputedAt    time.Time `json:"computedAt"`
}
