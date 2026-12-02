package main

import "time"

// Review 生命周期状态。
const (
	StatusOpen      = "open"      // 待评审
	StatusConfirmed = "confirmed" // 全部风险已人工确认
	StatusReopened  = "reopened"  // 表结构/索引变化后被重开
)

// 确认决定。
const (
	DecisionAccept  = "accept"  // 接受风险
	DecisionDismiss = "dismiss" // 驳回风险（误报）
)

// QuerySnapshot 查询快照：绑定拍摄时刻的表结构版本、索引版本与影响行规模。
type QuerySnapshot struct {
	ID            string         `json:"id"`
	SQL           string         `json:"sql"`
	Tables        []string       `json:"tables"`
	SchemaVersion map[string]int `json:"schemaVersion"` // table -> 表结构版本
	IndexVersion  map[string]int `json:"indexVersion"`  // table -> 索引版本
	AffectedRows  int64          `json:"affectedRows"`  // 影响行规模（mock 估算）
	CapturedAt    time.Time      `json:"capturedAt"`
}

// PlanStep 执行计划中的一个步骤。
type PlanStep struct {
	Table   string `json:"table"`
	Access  string `json:"access"` // ALL / index / range / ref
	Key     string `json:"key,omitempty"`
	Rows    int64  `json:"rows"`
	Comment string `json:"comment,omitempty"`
}

// Plan 一次评估得到的执行计划。
type Plan struct {
	Steps   []PlanStep `json:"steps"`
	Summary string     `json:"summary"`
}

// Risk 评审识别出的风险项。Explanation 由本地 mock 提供。
type Risk struct {
	ID          string `json:"id"`
	ReviewID    string `json:"reviewId"`
	Code        string `json:"code"` // FULL_SCAN / MISSING_WHERE / ...
	Title       string `json:"title"`
	Severity    string `json:"severity"` // high / medium / low
	Explanation string `json:"explanation"`
	Archived    bool   `json:"archived"` // 重开后成为旧风险（归档保留，不删除）
}

// Confirmation 人工确认项。并发确认全部保留，决策不一致时形成冲突。
type Confirmation struct {
	ID          string    `json:"id"`
	RiskID      string    `json:"riskId"`
	ReviewID    string    `json:"reviewId"`
	Operator    string    `json:"operator"`
	Decision    string    `json:"decision"`
	Note        string    `json:"note,omitempty"`
	BaseVersion int       `json:"baseVersion"` // 提交时看到的评审版本
	Stale       bool      `json:"stale"`       // 评审已变化，该确认基于旧版本
	Conflict    bool      `json:"conflict"`    // 与其他操作者并发决策冲突
	CreatedAt   time.Time `json:"createdAt"`
}

// Review 一次查询评审。
type Review struct {
	ID                string         `json:"id"`
	SnapshotID        string         `json:"snapshotId"`
	SQL               string         `json:"sql"`
	Tables            []string       `json:"tables"`
	Status            string         `json:"status"`
	Version           int            `json:"version"` // 每次重评估 +1，用于并发确认的基线
	SchemaVersion     map[string]int `json:"schemaVersion"`
	IndexVersion      map[string]int `json:"indexVersion"`
	AffectedRows      int64          `json:"affectedRows"`
	Plan              Plan           `json:"plan"`
	MissingConditions []string       `json:"missingConditions"`
	Risks             []Risk         `json:"risks"`
	ReopenReason      string         `json:"reopenReason,omitempty"`
	CreatedAt         time.Time      `json:"createdAt"`
	UpdatedAt         time.Time      `json:"updatedAt"`
}

// SchemaState 当前库表结构与索引版本登记表（mock 元数据）。
type SchemaState struct {
	SchemaVersion map[string]int `json:"schemaVersion"`
	IndexVersion  map[string]int `json:"indexVersion"`
}

// PlanDiff 两次评估之间的计划差异（mock 生成）。
type PlanDiff struct {
	ReviewID string   `json:"reviewId"`
	Changes  []string `json:"changes"`
}
