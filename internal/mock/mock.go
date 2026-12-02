// Package mock 提供本地确定性的价格风险评估与审批路径候选，
// 不依赖任何外部服务或网络。
package mock

import (
	"fmt"
	"strings"

	"prapproval/internal/domain"
)

const (
	// CFOThreshold 金额达到 5 万元（分）时必须财务总监终审。
	CFOThreshold domain.Cents = 5_000_000
	// ITThreshold 含 IT 类物品且金额达到 2 万元（分）时需要 IT 负责人审核。
	ITThreshold domain.Cents = 2_000_000

	riskHighBPS   = 1500
	riskMediumBPS = 500
)

// PathInput 是路径规划所需的申请摘要。
type PathInput struct {
	TotalCents domain.Cents `json:"total_cents"`
	Categories []string     `json:"categories"`
	HighRisk   bool         `json:"high_risk"`
}

// StepSpec 是候选路径中的角色环节（审批人由服务层按当前名册解析）。
type StepSpec struct {
	Seq       int    `json:"seq"`
	Role      string `json:"role"`
	RoleLabel string `json:"role_label"`
}

// Candidate 是 mock 返回的一条路径候选。
type Candidate struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Summary        string     `json:"summary"`
	MatchReasons   []string   `json:"match_reasons"`
	Steps          []StepSpec `json:"steps"`
	EstimatedHours int        `json:"estimated_hours"`
	Recommended    bool       `json:"recommended"`
	Eligible       bool       `json:"eligible"`
	IneligibleWhy  string     `json:"ineligible_reason,omitempty"`
}

// PriceRisk 以 mock 市场参考价为基准评估快照单价的价格风险。
func PriceRisk(item domain.LineItem, catalog domain.CatalogItem) domain.RiskFlag {
	ref := catalog.MarketRefCents
	driftBPS := 0
	if ref > 0 {
		diff := int64(item.UnitPriceCents - ref)
		driftBPS = int(diff * 10000 / int64(ref))
	}
	level := domain.RiskLow
	reason := fmt.Sprintf("快照单价 %s 元与 mock 市场参考价 %s 元基本一致（偏离 %d bps）",
		yuan(item.UnitPriceCents), yuan(ref), driftBPS)
	switch {
	case driftBPS >= riskHighBPS:
		level = domain.RiskHigh
		reason = fmt.Sprintf("快照单价高于 mock 市场参考价 %d bps（≥15%%），存在明显价格风险", driftBPS)
	case driftBPS >= riskMediumBPS:
		level = domain.RiskMedium
		reason = fmt.Sprintf("快照单价高于 mock 市场参考价 %d bps（5%%~15%%），建议比价", driftBPS)
	case driftBPS <= -riskMediumBPS:
		level = domain.RiskMedium
		reason = fmt.Sprintf("快照单价低于 mock 市场参考价 %d bps，需核实配置与报价真实性", -driftBPS)
	}
	return domain.RiskFlag{
		SKU:                item.SKU,
		Name:               item.Name,
		Level:              level,
		Reason:             reason,
		SnapshotPriceCents: item.UnitPriceCents,
		MarketRefCents:     ref,
		DriftBPS:           driftBPS,
	}
}

// EvaluateRisks 批量评估并返回最高风险等级。
func EvaluateRisks(items []domain.LineItem, catalogBySKU map[string]domain.CatalogItem) ([]domain.RiskFlag, string) {
	flags := make([]domain.RiskFlag, 0, len(items))
	top := domain.RiskLow
	for _, item := range items {
		catalog, ok := catalogBySKU[item.SKU]
		if !ok {
			catalog = domain.CatalogItem{SKU: item.SKU, MarketRefCents: item.UnitPriceCents}
		}
		flag := PriceRisk(item, catalog)
		flags = append(flags, flag)
		top = higherRisk(top, flag.Level)
	}
	return flags, top
}

func higherRisk(a, b string) string {
	rank := map[string]int{domain.RiskLow: 0, domain.RiskMedium: 1, domain.RiskHigh: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// PlanPath 返回本地 mock 给出的路径候选；服务端提交时必须按同一规则复核所选候选。
func PlanPath(in PathInput, roles []domain.Role) []Candidate {
	label := make(map[string]string, len(roles))
	for _, role := range roles {
		label[role.Role] = role.Label
	}
	hasIT := false
	for _, category := range in.Categories {
		if category == "it_equipment" || category == "it_accessory" {
			hasIT = true
		}
	}
	highValue := in.TotalCents >= CFOThreshold
	itRequired := hasIT && in.TotalCents >= ITThreshold

	required := []string{"dept_manager"}
	reasons := []string{"所有采购申请先经部门经理确认需求与预算归属"}
	if itRequired {
		required = append(required, "it_director")
		reasons = append(reasons, fmt.Sprintf("含 IT 类物品且金额 %s 元 ≥ 2 万元，加 IT 负责人专项审核", yuan(in.TotalCents)))
	}
	required = append(required, "finance")
	reasons = append(reasons, "财务核对预算版本余额与预留额度")
	if highValue {
		required = append(required, "cfo")
		reasons = append(reasons, fmt.Sprintf("申请金额 %s 元 ≥ 5 万元，需财务总监终审", yuan(in.TotalCents)))
	}

	canonical := []string{"dept_manager", "it_director", "finance", "cfo"}
	standardRoles := orderedRoles(required, canonical)

	candidates := []Candidate{
		{
			ID:             "path-standard",
			Name:           "标准分级审批",
			Summary:        "按金额与品类触发的最小合规链路",
			MatchReasons:   reasons,
			Steps:          toSteps(standardRoles, label),
			EstimatedHours: 24,
			Recommended:    true,
			Eligible:       true,
		},
	}

	fastRoles := []string{"dept_manager", "finance"}
	fastBlocked := fastBlockReason(in, hasIT, itRequired, highValue)
	candidates = append(candidates, Candidate{
		ID:             "path-fast",
		Name:           "简易快速审批",
		Summary:        "仅部门经理 + 财务，适合小额低风险采购",
		MatchReasons:   []string{"环节最少，适合金额较小且无专项管控要求的申请"},
		Steps:          toSteps(fastRoles, label),
		EstimatedHours: 8,
		Eligible:       fastBlocked == "",
		IneligibleWhy:  fastBlocked,
	})

	strictRoles := []string{"dept_manager", "it_director", "finance", "cfo"}
	if !sameRoleSequence(strictRoles, standardRoles) {
		candidates = append(candidates, Candidate{
			ID:             "path-strict",
			Name:           "全链路加严审批",
			Summary:        "部门、IT、财务、财务总监全部环节",
			MatchReasons:   []string{"在标准链路外补齐全部控制环节，适合高风险或审慎采购"},
			Steps:          toSteps(strictRoles, label),
			EstimatedHours: 48,
			Eligible:       true,
		})
	}
	return candidates
}

func fastBlockReason(in PathInput, hasIT, itRequired, highValue bool) string {
	var why []string
	if highValue {
		why = append(why, fmt.Sprintf("金额 %s 元达到 5 万元阈值，必须包含财务总监", yuan(in.TotalCents)))
	}
	if itRequired {
		why = append(why, "IT 类物品金额达到 2 万元阈值，必须包含 IT 负责人")
	}
	if in.HighRisk {
		why = append(why, "存在中/高价格风险，不能走简易路径")
	}
	return strings.Join(why, "；")
}

// FindCandidate 按 ID 复核候选；候选不存在或当前不可选时返回错误说明。
func FindCandidate(in PathInput, roles []domain.Role, candidateID string) (*Candidate, error) {
	for _, c := range PlanPath(in, roles) {
		if c.ID == candidateID {
			if !c.Eligible {
				return nil, fmt.Errorf("路径候选 %s 不适用于本申请：%s", c.ID, c.IneligibleWhy)
			}
			return &c, nil
		}
	}
	return nil, fmt.Errorf("未知路径候选 %q", candidateID)
}

func orderedRoles(required, canonical []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(required))
	for _, role := range canonical {
		for _, r := range required {
			if r == role && !seen[role] {
				out = append(out, role)
				seen[role] = true
			}
		}
	}
	for _, r := range required {
		if !seen[r] {
			out = append(out, r)
		}
	}
	return out
}

func toSteps(roles []string, label map[string]string) []StepSpec {
	steps := make([]StepSpec, 0, len(roles))
	for i, role := range roles {
		name := label[role]
		if name == "" {
			name = role
		}
		steps = append(steps, StepSpec{Seq: i + 1, Role: role, RoleLabel: name})
	}
	return steps
}

func sameRoleSequence(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func yuan(c domain.Cents) string {
	negative := c < 0
	if negative {
		c = -c
	}
	whole := c / 100
	frac := c % 100
	sign := ""
	if negative {
		sign = "-"
	}
	return fmt.Sprintf("%s%d.%02d", sign, whole, frac)
}
