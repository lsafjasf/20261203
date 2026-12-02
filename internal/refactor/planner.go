package refactor

import (
	"context"
	"fmt"
	"time"
)

type Planner struct {
	Analyzer Analyzer
	Mock     LocalMock
}

func (p Planner) Build(ctx context.Context, id string, graph SourceGraph) (Plan, error) {
	analysis, err := p.Analyzer.Analyze(ctx, graph)
	if err != nil {
		return Plan{}, err
	}
	recommendations, validations, err := p.Mock.Suggest(ctx, analysis)
	if err != nil {
		return Plan{}, err
	}
	if id == "" {
		id = "plan-" + hashValue(graph.Target.Path+graph.Target.Symbol)
	}
	now := time.Now().UTC()
	plan := Plan{
		ID:              id,
		Title:           "计费计算入口增量重构",
		Target:          fmt.Sprintf("%s:%d · %s", graph.Target.Path, graph.Target.Line, graph.Target.Symbol),
		Status:          StatusPlanned,
		CreatedAt:       now,
		UpdatedAt:       now,
		Analysis:        analysis,
		Recommendations: recommendations,
		ValidationOrder: validations,
		Dependencies:    append([]Dependency(nil), graph.Dependencies...),
	}
	sharedIDs := sharedLocationIDs(analysis.SharedModules)
	plan.Steps = []PlanStep{
		{
			ID: "step-shared", Order: 1, Title: "收敛共享金额边界",
			Description: "只重算共享金额与舍入位置，冻结调用方依赖的行为契约。",
			Type:        "code-update", Status: StepPending, AffectedLocationIDs: sharedIDs,
		},
		{
			ID: "step-verify-shared", Order: 2, Title: "验证共享模块契约",
			Description: "执行本地 mock 生成的共享模块验证任务。",
			Type:        "verify", Status: StepPending, VerificationIDs: []string{"verify-shared"},
		},
		{
			ID: "step-target", Order: 3, Title: "迁移计费计算入口",
			Description: "仅重算目标入口和折扣计算，不扫描未受影响文件。",
			Type:        "code-update", Status: StepPending,
			AffectedLocationIDs: []string{"loc-invoice", "loc-discount"},
		},
		{
			ID: "step-verify-callers", Order: 4, Title: "验证调用方契约",
			Description: "覆盖结账、订阅和管理端预览三个调用方。",
			Type:        "verify", Status: StepPending, VerificationIDs: []string{"verify-callers"},
		},
		{
			ID: "step-external-preview", Order: 5, Title: "刷新计费预览缓存",
			Description: "以稳定幂等键调用本地外部接口 mock，失败恢复时不重复提交。",
			Type:        "external", Status: StepPending, IdempotencyKey: id + ":preview-cache:v1",
		},
		{
			ID: "step-verify-regression", Order: 6, Title: "运行完整计费回归",
			Description: "按本地 mock 指定的验证顺序执行最终回归。",
			Type:        "verify", Status: StepPending, VerificationIDs: []string{"verify-regression"},
		},
	}
	return plan, nil
}

func DemoGraph() SourceGraph {
	target := Location{ID: "loc-invoice", Path: "src/billing/invoice.ts", Symbol: "calculateInvoice", Line: 42, Kind: "definition"}
	return SourceGraph{
		Target: target,
		Locations: []Location{
			target,
			{ID: "loc-discount", Path: "src/billing/discount.ts", Symbol: "applyDiscount", Line: 18, Kind: "definition"},
			{ID: "loc-money", Path: "src/shared/money.ts", Symbol: "normalizeAmount", Line: 11, Kind: "shared"},
			{ID: "loc-rounding", Path: "src/shared/rounding.ts", Symbol: "roundHalfEven", Line: 8, Kind: "shared"},
		},
		RelatedIDs: []string{"loc-discount"},
		CallSites: []CallSite{
			{Path: "src/checkout/checkout.ts", Symbol: "processCheckout", Line: 88, Expression: "calculateInvoice(cart, customer)", TargetID: "loc-invoice"},
			{Path: "src/billing/subscription.ts", Symbol: "renewSubscription", Line: 31, Expression: "calculateInvoice(plan, account)", TargetID: "loc-invoice"},
			{Path: "src/admin/preview.ts", Symbol: "previewInvoice", Line: 17, Expression: "calculateInvoice(draft, admin)", TargetID: "loc-invoice"},
		},
		Tests: []TestFile{
			{Path: "tests/billing/invoice.test.ts", Name: "invoice totals and discounts", Cases: 8, Covered: []string{"loc-invoice", "loc-discount"}, TargetHit: true},
			{Path: "tests/checkout/checkout.test.ts", Name: "checkout completion", Cases: 5, Covered: []string{"caller-processCheckout"}, TargetHit: false},
			{Path: "tests/shared/money.test.ts", Name: "money normalization", Cases: 6, Covered: []string{"loc-money", "loc-rounding"}, TargetHit: false},
		},
		SharedUses: []SharedUse{
			{Path: "src/shared/money.ts", Symbol: "normalizeAmount", UsedBy: []string{"src/billing/invoice.ts", "src/billing/discount.ts", "src/checkout/checkout.ts"}, LocationID: "loc-money"},
			{Path: "src/shared/rounding.ts", Symbol: "roundHalfEven", UsedBy: []string{"src/billing/invoice.ts", "src/billing/discount.ts"}, LocationID: "loc-rounding"},
		},
		Dependencies: []Dependency{
			{Module: "typescript", Version: "5.7.3", LockRef: "sha256:typescript-5.7.3"},
			{Module: "vitest", Version: "3.0.5", LockRef: "sha256:vitest-3.0.5"},
			{Module: "@stripe/stripe-js", Version: "5.5.0", LockRef: "sha256:stripe-5.5.0"},
		},
	}
}
