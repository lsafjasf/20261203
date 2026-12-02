// Package domain 定义营销活动任务看板的核心领域模型。
// 所有结构均可直接序列化为 JSON，用于 JSON 文件留存与 HTTP API。
package domain

import "time"

// 任务状态。
const (
	StatusTodo    = "todo"    // 待开始
	StatusDoing   = "doing"   // 进行中
	StatusDone    = "done"    // 已完成
	StatusFailed  = "failed"  // 执行失败（外部渠道）
	StatusBlocked = "blocked" // 被依赖阻塞
)

// 任务阶段（生成器固定产出的四类核心任务 + 跨团队前置任务）。
const (
	KindAudience = "audience" // 人群圈选（数据团队，跨团队依赖起点）
	KindCreative = "creative" // 素材制作
	KindApproval = "approval" // 素材审批
	KindSend     = "send"     // 渠道发送（调用外部渠道 mock 网关）
	KindCheck    = "check"    // 投放检查
)

// 补偿点状态。
const (
	CompPending  = "pending"  // 待补偿
	CompResolved = "resolved" // 已补偿/已恢复
)

// 补偿动作类型。
const (
	ActionRetry      = "retry"      // 重试原渠道
	ActionReroute    = "reroute"    // 切换备用渠道
	ActionCompensate = "compensate" // 执行补偿动作（补偿券/致歉通知）
)

// CampaignInput 是运营在页面上录入的活动目标、渠道与日期。
type CampaignInput struct {
	Name      string   `json:"name"`
	Goal      string   `json:"goal"`
	Channels  []string `json:"channels"`
	StartDate string   `json:"startDate"` // YYYY-MM-DD
	EndDate   string   `json:"endDate"`   // YYYY-MM-DD
	Owner     string   `json:"owner"`
}

// Campaign 一次营销活动及其完整任务 DAG。
type Campaign struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Goal        string       `json:"goal"`
	GoalLabel   string       `json:"goalLabel"`
	Channels    []string     `json:"channels"`
	StartDate   string       `json:"startDate"`
	EndDate     string       `json:"endDate"`
	Owner       string       `json:"owner"`
	Status      string       `json:"status"` // active | completed
	Tasks       []*Task      `json:"tasks"`
	DelayEvents []DelayEvent `json:"delayEvents"`
	Warnings    []string     `json:"warnings,omitempty"`
	CreatedAt   time.Time    `json:"createdAt"`
	UpdatedAt   time.Time    `json:"updatedAt"`
}

// Task 看板上的一张任务卡片，依赖以任务 ID 列表表示（DAG 边）。
type Task struct {
	ID           string         `json:"id"`
	CampaignID   string         `json:"campaignId"`
	Seq          int            `json:"seq"` // 全局执行顺序（1 起），负责人可调整
	Kind         string         `json:"kind"`
	Stage        string         `json:"stage"` // 中文阶段名
	Title        string         `json:"title"`
	Channel      string         `json:"channel,omitempty"`
	ChannelName  string         `json:"channelName,omitempty"`
	Team         string         `json:"team"`
	Owner        string         `json:"owner"`
	Deps         []string       `json:"deps"`
	Status       string         `json:"status"`
	Locked       bool           `json:"locked"`
	LockInfo     *LockInfo      `json:"lockInfo,omitempty"`
	DurationDays int            `json:"durationDays"`
	BaseStart    string         `json:"baseStart"` // 未受延期影响的基线开始日
	BaseEnd      string         `json:"baseEnd"`
	PlannedStart string         `json:"plannedStart"` // 传播延期后的计划开始日
	PlannedEnd   string         `json:"plannedEnd"`
	OwnDelayDays int            `json:"ownDelayDays"` // 直接登记在本任务上的延期
	ShiftDays    int            `json:"shiftDays"`    // 含上游传播后的总偏移
	Attempts     int            `json:"attempts"`
	LastError    string         `json:"lastError,omitempty"`
	Suggestion   *Suggestion    `json:"suggestion,omitempty"`
	Result       map[string]any `json:"result,omitempty"`
	RouteHistory []RouteHop     `json:"routeHistory,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
	UpdatedAt    time.Time      `json:"updatedAt"`
	CompletedAt  *time.Time     `json:"completedAt,omitempty"`
}

// LockInfo 记录任务被锁定的来源与原因。
type LockInfo struct {
	By     string    `json:"by"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

// RouteHop 记录一次渠道发送尝试（含失败与改道），保留完整步骤痕迹。
type RouteHop struct {
	Channel     string    `json:"channel"`
	ChannelName string    `json:"channelName"`
	Attempt     int       `json:"attempt"`
	OK          bool      `json:"ok"`
	MessageID   string    `json:"messageId,omitempty"`
	Error       string    `json:"error,omitempty"`
	At          time.Time `json:"at"`
}

// Suggestion 本地 mock 提供的素材 / 审批 / 发送建议。
type Suggestion struct {
	Type      string            `json:"type"`
	Title     string            `json:"title,omitempty"`
	Copy      string            `json:"copy,omitempty"`
	Spec      string            `json:"spec,omitempty"`
	Approver  string            `json:"approver,omitempty"`
	Checklist []string          `json:"checklist,omitempty"`
	Risk      string            `json:"risk,omitempty"`
	SLAHours  int               `json:"slaHours,omitempty"`
	BestTime  string            `json:"bestTime,omitempty"`
	Segment   string            `json:"segment,omitempty"`
	Reach     string            `json:"reach,omitempty"`
	Extra     map[string]string `json:"extra,omitempty"`
}

// DelayEvent 一次延期登记及其在 DAG 上的传播结果。
type DelayEvent struct {
	ID         string        `json:"id"`
	CampaignID string        `json:"campaignId"`
	TaskID     string        `json:"taskId"`
	TaskTitle  string        `json:"taskTitle"`
	Team       string        `json:"team"`
	Source     string        `json:"source"` // manual | channel
	Days       int           `json:"days"`
	Reason     string        `json:"reason"`
	CrossTeam  bool          `json:"crossTeam"`
	Propagated []Propagation `json:"propagated"`
	CreatedAt  time.Time     `json:"createdAt"`
}

// Propagation 描述延期传播到的一个下游任务。
type Propagation struct {
	TaskID    string `json:"taskId"`
	Title     string `json:"title"`
	Team      string `json:"team"`
	Days      int    `json:"days"`
	CrossTeam bool   `json:"crossTeam"`
	Via       string `json:"via"` // 传播路径上的直接上游任务标题
}

// LockRecord 锁定 / 解锁台账，追加写入 data/locks.json。
type LockRecord struct {
	ID         string    `json:"id"`
	CampaignID string    `json:"campaignId"`
	TaskID     string    `json:"taskId"`
	TaskTitle  string    `json:"taskTitle"`
	Action     string    `json:"action"` // lock | unlock
	By         string    `json:"by"`
	Reason     string    `json:"reason"`
	At         time.Time `json:"at"`
}

// CompensationPoint 外部渠道失败后生成的补偿点，持久化到 data/compensations.json。
type CompensationPoint struct {
	ID          string       `json:"id"`
	CampaignID  string       `json:"campaignId"`
	TaskID      string       `json:"taskId"`
	TaskTitle   string       `json:"taskTitle"`
	Channel     string       `json:"channel"`
	ChannelName string       `json:"channelName"`
	Stage       string       `json:"stage"`
	Trigger     string       `json:"trigger"`
	Reason      string       `json:"reason"`
	Status      string       `json:"status"`
	CreatedAt   time.Time    `json:"createdAt"`
	UpdatedAt   time.Time    `json:"updatedAt"`
	Actions     []CompAction `json:"actions"`
}

// CompAction 补偿点上可执行（或已执行）的补偿动作。
type CompAction struct {
	Type       string         `json:"type"`
	Label      string         `json:"label"`
	Status     string         `json:"status"` // available | executed | failed
	Detail     string         `json:"detail,omitempty"`
	ExecutedAt *time.Time     `json:"executedAt,omitempty"`
	Result     map[string]any `json:"result,omitempty"`
}
