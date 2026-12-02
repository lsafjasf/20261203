package service

import (
	"fmt"

	"prapproval/internal/domain"
)

// Error 是带 HTTP 状态与机器可读码的业务错误。
type Error struct {
	Status int
	Code   string
	Msg    string
}

func (e *Error) Error() string { return fmt.Sprintf("[%s] %s", e.Code, e.Msg) }

func validationError(format string, args ...any) *Error {
	return &Error{Status: 400, Code: "validation_failed", Msg: fmt.Sprintf(format, args...)}
}

func notFoundError(code, format string, args ...any) *Error {
	return &Error{Status: 404, Code: code, Msg: fmt.Sprintf(format, args...)}
}

func conflictError(code, format string, args ...any) *Error {
	return &Error{Status: 409, Code: code, Msg: fmt.Sprintf(format, args...)}
}

func forbiddenError(code, format string, args ...any) *Error {
	return &Error{Status: 403, Code: code, Msg: fmt.Sprintf(format, args...)}
}

// ItemInput 提交时的目录行。
type ItemInput struct {
	SKU      string `json:"sku"`
	Quantity int    `json:"quantity"`
}

// SubmitInput 新建采购申请。
type SubmitInput struct {
	Title           string      `json:"title"`
	ApplicantID     string      `json:"applicant_id"`
	BudgetVersionID string      `json:"budget_version_id"`
	CandidateID     string      `json:"candidate_id"`
	Items           []ItemInput `json:"items"`
}

// ApprovalInput 审批动作。
type ApprovalInput struct {
	ApproverID string `json:"approver_id"`
	Decision   string `json:"decision"`
	Comment    string `json:"comment"`
}

// WithdrawInput 撤回动作。
type WithdrawInput struct {
	ApplicantID string `json:"applicant_id"`
}

// AdjustBudgetInput 调整已有预算版本总额。
type AdjustBudgetInput struct {
	TotalCents int64  `json:"total_cents"`
	Note       string `json:"note"`
}

// PublishBudgetInput 为预算家族发布新版本。
type PublishBudgetInput struct {
	BudgetID   string `json:"budget_id"`
	TotalCents int64  `json:"total_cents"`
	Note       string `json:"note"`
}

// AssignApproverInput 变更角色对应的审批人。
type AssignApproverInput struct {
	ApproverID string `json:"approver_id"`
}

// BudgetChangeResult 预算变更后的重算结果。
type BudgetChangeResult struct {
	BudgetVersionID string   `json:"budget_version_id"`
	ChangeKind      string   `json:"change_kind"`
	Affected        []string `json:"affected"`
	Recomputed      []string `json:"recomputed"`
	Blocked         []string `json:"blocked"`
}

// ApproverChangeResult 审批人变更后的重算结果。
type ApproverChangeResult struct {
	Role         string   `json:"role"`
	ApproverID   string   `json:"approver_id"`
	ApproverName string   `json:"approver_name"`
	Affected     []string `json:"affected"`
	Recomputed   []string `json:"recomputed"`
	Blocked      []string `json:"blocked"`
}

// Detail 申请单详情，附带不可变意见与预留记录。
type Detail struct {
	*domain.Requisition
	Opinions     []domain.Opinion     `json:"opinions"`
	Reservations []domain.Reservation `json:"reservations"`
}

// BudgetView 预算版本及其占用/可用额度。
type BudgetView struct {
	domain.BudgetVersion
	OccupiedCents  domain.Cents `json:"occupied_cents"`
	AvailableCents domain.Cents `json:"available_cents"`
}

// Bootstrap 首页/工作台初始化数据。
type Bootstrap struct {
	Budgets []BudgetView         `json:"budgets"`
	Catalog []domain.CatalogItem `json:"catalog"`
	Roster  domain.RosterFile    `json:"roster"`
}

// RiskPreview 价格风险预览结果。
type RiskPreview struct {
	Flags      []domain.RiskFlag `json:"flags"`
	TotalCents domain.Cents      `json:"total_cents"`
	TopLevel   string            `json:"top_level"`
}
