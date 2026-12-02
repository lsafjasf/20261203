package main

import "time"

// Status 四态结果模型：未执行、成功、失败可重试、结果未知；
// ended 为挂起任务被手工结束后的终态。
type Status string

const (
	StatusNotExecuted     Status = "not_executed"
	StatusSuccess         Status = "success"
	StatusFailedRetryable Status = "failed_retryable"
	StatusUnknown         Status = "unknown"
	StatusEnded           Status = "ended"
)

// Attempt 调用链中的一次实际执行尝试。
type Attempt struct {
	Seq        int       `json:"seq"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	Outcome    Status    `json:"outcome"`
	Detail     string    `json:"detail"`
}

// Chain 同一幂等键下的一次工具调用编排（调用链）。
type Chain struct {
	ID             string    `json:"id"`
	IdempotencyKey string    `json:"idempotency_key"`
	Tool           string    `json:"tool"`
	Payload        string    `json:"payload"`
	MockOutcome    string    `json:"mock_outcome"`
	Status         Status    `json:"status"`
	Attempts       []Attempt `json:"attempts"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// UnknownRecord 结果未知记录，持久化到 unknowns.json。
type UnknownRecord struct {
	ChainID        string    `json:"chain_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	Tool           string    `json:"tool"`
	Reconciled     bool      `json:"reconciled"`
	ReconcileNote  string    `json:"reconcile_note"`
	CreatedAt      time.Time `json:"created_at"`
}

// Compensation 手工结束挂起任务时写入的补偿记录。
type Compensation struct {
	ChainID        string    `json:"chain_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	Reason         string    `json:"reason"`
	CreatedAt      time.Time `json:"created_at"`
}
