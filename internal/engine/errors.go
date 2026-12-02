package engine

import "errors"

// 业务错误哨兵，API 层据此映射 HTTP 状态码。
var (
	ErrNotFound       = errors.New("资源不存在")
	ErrInvalidInput   = errors.New("输入不合法")
	ErrDependency     = errors.New("存在未完成的前置依赖")
	ErrLocked         = errors.New("任务已锁定，不能调整顺序")
	ErrOrderViolation = errors.New("调整顺序违反依赖先后约束")
	ErrState          = errors.New("当前任务状态不允许该操作")
	ErrCompResolved   = errors.New("补偿点已经闭环")
)

// DelayRequest 延期登记请求。
type DelayRequest struct {
	TaskID string `json:"taskId"`
	Days   int    `json:"days"`
	Reason string `json:"reason"`
	Source string `json:"source"` // manual | channel
	By     string `json:"by"`
}

// MoveRequest 顺序调整请求：up / down 与相邻任务交换。
type MoveRequest struct {
	Direction string `json:"direction"`
	By        string `json:"by"`
}

// LockRequest 锁定 / 解锁请求。
type LockRequest struct {
	By     string `json:"by"`
	Reason string `json:"reason"`
}

// ActionRequest 补偿动作 / 通用操作请求。
type ActionRequest struct {
	By string `json:"by"`
}
