package refactor

import (
	"context"
	"encoding/json"
	"fmt"
)

type LocalMock struct {
	Version string
}

type ExternalResult struct {
	StatusCode int
	Body       string
}

func (m LocalMock) Suggest(ctx context.Context, analysis Analysis) ([]Recommendation, []Verification, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	recommendations := []Recommendation{
		{
			ID:        "rec-shared-boundary",
			Title:     "先稳定共享金额边界",
			Rationale: fmt.Sprintf("%d 个共享模块被计费链路复用，先锁定舍入与金额格式可避免调用方行为漂移。", len(analysis.SharedModules)),
			Priority:  "high",
			Affected:  sharedLocationIDs(analysis.SharedModules),
			Source:    m.source(),
		},
		{
			ID:        "rec-caller-contract",
			Title:     "用调用方契约包住入口迁移",
			Rationale: fmt.Sprintf("已识别 %d 个调用方，入口调整前先冻结外部行为并优先覆盖高风险调用点。", len(analysis.Callers)),
			Priority:  "high",
			Affected:  callerLocationIDs(analysis),
			Source:    m.source(),
		},
		{
			ID:        "rec-target-incremental",
			Title:     "仅迁移受影响计算位置",
			Rationale: fmt.Sprintf("共 %d 个受影响位置；代码更新复用影响分析结果，不触发全仓重算。", len(analysis.ImpactedLocations)),
			Priority:  "medium",
			Affected:  impactedIDs(analysis.ImpactedLocations),
			Source:    m.source(),
		},
	}
	validations := []Verification{
		{ID: "verify-shared", Name: "共享金额模块契约", Kind: "unit", Command: "npm test -- --run tests/shared/money.test.ts", StepOrder: 2, Source: m.source()},
		{ID: "verify-callers", Name: "调用方兼容性检查", Kind: "contract", Command: "npm test -- --run tests/checkout tests/billing", StepOrder: 4, Source: m.source()},
		{ID: "verify-regression", Name: "完整计费回归", Kind: "regression", Command: "npm test -- --run tests/billing tests/checkout", StepOrder: 6, Source: m.source()},
	}
	return recommendations, validations, nil
}

func (m LocalMock) Verify(ctx context.Context, task VerificationTask) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s: passed by %s (0 failures)", task.Name, m.source()), nil
}

func (m LocalMock) CallExternal(ctx context.Context, key string, payload any) (ExternalResult, error) {
	if err := ctx.Err(); err != nil {
		return ExternalResult{}, err
	}
	body, err := json.Marshal(map[string]any{
		"ok":          true,
		"idempotency": key,
		"mock":        m.source(),
		"revision":    hashValue(payload),
	})
	if err != nil {
		return ExternalResult{}, err
	}
	return ExternalResult{StatusCode: 200, Body: string(body)}, nil
}

func (m LocalMock) source() string {
	if m.Version == "" {
		return "local-mock"
	}
	return "local-mock/" + m.Version
}

func sharedLocationIDs(shared []SharedModule) []string {
	out := make([]string, 0, len(shared))
	for _, item := range shared {
		out = append(out, item.LocationID)
	}
	return out
}

func callerLocationIDs(analysis Analysis) []string {
	out := make([]string, 0, len(analysis.Callers))
	for _, item := range analysis.Callers {
		out = append(out, item.Location.ID)
	}
	return out
}

func impactedIDs(locations []Location) []string {
	out := make([]string, 0, len(locations))
	for _, item := range locations {
		out = append(out, item.ID)
	}
	return out
}
