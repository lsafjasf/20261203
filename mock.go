package main

import (
	"fmt"
	"math/rand/v2"
)

// MockTool 本地模拟的外部工具。行为由请求的 mock_outcome 控制：
// success / retryable_fail / unknown / random。
type MockTool struct{}

type ToolResult struct {
	Outcome Status
	Detail  string
}

func (MockTool) Execute(tool, payload, mockOutcome string, attempt int) ToolResult {
	outcome := mockOutcome
	if outcome == "" || outcome == "random" {
		switch rand.IntN(3) {
		case 0:
			outcome = "success"
		case 1:
			outcome = "retryable_fail"
		default:
			outcome = "unknown"
		}
	}
	switch outcome {
	case "success":
		return ToolResult{StatusSuccess, fmt.Sprintf("工具 %s 执行成功（第 %d 次尝试）", tool, attempt)}
	case "retryable_fail":
		return ToolResult{StatusFailedRetryable, fmt.Sprintf("工具 %s 返回可重试错误：临时依赖不可用", tool)}
	default:
		return ToolResult{StatusUnknown, "请求已发出但响应超时，执行结果未知"}
	}
}

// MockRetryJudge 本地模拟的重试判断器：决定是否值得重试及退避毫秒数。
type MockRetryJudge struct{ MaxAttempts int }

func (j MockRetryJudge) Advise(attempt int) (retry bool, backoffMs int, note string) {
	if attempt >= j.MaxAttempts {
		return false, 0, fmt.Sprintf("已达最大尝试次数 %d，停止重试", j.MaxAttempts)
	}
	return true, 100 * attempt, fmt.Sprintf("第 %d 次失败可重试，退避 %dms", attempt, 100*attempt)
}

// MockReconciler 本地模拟的外部对账服务。
// 规则：mock_outcome=reconcile_success 视为对账出成功；
// reconcile_not_executed 视为外部确认未执行（可安全重发）；
// 其余首次查询返回 not_found（保持挂起），再次查询返回成功。
type MockReconciler struct {
	queries map[string]int
}

func NewMockReconciler() *MockReconciler { return &MockReconciler{queries: map[string]int{}} }

type ReconcileResult struct {
	Found   bool   // 外部是否有该幂等键的记录
	Outcome Status // 外部记录的结果
	Note    string
}

func (r *MockReconciler) Query(idempotencyKey, mockOutcome string) ReconcileResult {
	r.queries[idempotencyKey]++
	n := r.queries[idempotencyKey]
	switch mockOutcome {
	case "reconcile_success":
		return ReconcileResult{true, StatusSuccess, "对账命中：外部记录显示已成功"}
	case "reconcile_not_executed":
		return ReconcileResult{true, StatusNotExecuted, "对账命中：外部确认未执行，可安全重发"}
	}
	if n >= 2 {
		return ReconcileResult{true, StatusSuccess, fmt.Sprintf("第 %d 次对账命中：外部记录显示已成功", n)}
	}
	return ReconcileResult{false, StatusUnknown, "对账未命中：外部暂无记录，保持挂起"}
}
