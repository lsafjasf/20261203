package store

import (
	"encoding/json"
	"sort"

	"metricqa/internal/domain"
)

func sortStrings(in []string) { sort.Strings(in) }

// SeedData 是本地 mock 目录：两个租户各自独立，任何查询都不能跨租户拼接。
type SeedData struct{}

func (SeedData) apply(s *Store) {
	s.users["token-retail-analyst"] = &domain.User{
		ID: "u-retail-1", Name: "零售分析师", TenantID: "retail",
		Permissions: []string{domain.PermRead},
	}
	s.users["token-retail-admin"] = &domain.User{
		ID: "u-retail-2", Name: "零售管理员", TenantID: "retail",
		Permissions: []string{domain.PermRead, domain.PermAdmin},
	}
	s.users["token-fin-admin"] = &domain.User{
		ID: "u-fin-1", Name: "消金管理员", TenantID: "consumer-finance",
		Permissions: []string{domain.PermRead, domain.PermAdmin},
	}

	s.metrics["retail"] = map[string]*domain.Metric{
		"gmv":         retailGMV(),
		"refund_rate": retailRefundRate(),
		"arpu":        retailARPU(),
	}
	s.metrics["consumer-finance"] = map[string]*domain.Metric{
		"npl_ratio": financeNPLRatio(),
	}
	s.catalogRevision["retail"] = 1
	s.catalogRevision["consumer-finance"] = 1
}

func source(id, versionID, system, field, value, effectiveFrom string) domain.Source {
	return domain.Source{
		System:        system,
		RecordID:      id + "#" + versionID + "#" + field,
		VersionID:     versionID,
		EffectiveFrom: effectiveFrom,
		Hash:          domain.ContentHash(value),
		FetchedAt:     "2026-11-30T08:00:00Z",
	}
}

func sources(id string, v *domain.MetricVersion) map[string]domain.Source {
	return map[string]domain.Source{
		"definition": source(id, v.ID, "metric-catalog", "definition", v.Definition, v.EffectiveFrom),
		"formula":    source(id, v.ID, "metric-catalog", "formula", v.Formula, v.EffectiveFrom),
		"owner":      source(id, v.ID, "owner-directory", "owner", v.Owner, v.EffectiveFrom),
		"effective":  source(id, v.ID, "metric-catalog", "effective", v.EffectiveFrom, v.EffectiveFrom),
	}
}

func retailGMV() *domain.Metric {
	v1 := &domain.MetricVersion{
		ID: "gmv-v1", Definition: "成交总额，含退款订单，按下单口径统计",
		Formula: "sum(order_paid_amount)", Owner: "张敏",
		EffectiveFrom: "2026-01-01T00:00:00Z", Status: "superseded",
		Value: 1200000, CalcGeneration: 1, UpdatedAt: "2026-03-31T10:00:00Z",
	}
	v2 := &domain.MetricVersion{
		ID: "gmv-v2", Definition: "成交总额，剔除已退款订单，按支付口径统计",
		Formula: "sum(order_paid_amount)-sum(refund_amount)", Owner: "张敏",
		EffectiveFrom: "2026-04-01T00:00:00Z", Status: "superseded",
		Value: 1180000, CalcGeneration: 2, UpdatedAt: "2026-08-31T10:00:00Z",
	}
	v3 := &domain.MetricVersion{
		ID: "gmv-v3", Definition: "成交总额，剔除退款且仅统计自营渠道订单",
		Formula: "sum(order_paid_amount)-sum(refund_amount) where channel='self'",
		Owner:   "李航", EffectiveFrom: "2026-09-01T00:00:00Z", Status: "active",
		Value: 980000, CalcGeneration: 3, UpdatedAt: "2026-11-30T08:00:00Z",
	}
	for _, v := range []*domain.MetricVersion{v1, v2, v3} {
		v.Sources = sources("gmv", v)
	}
	return &domain.Metric{
		ID: "gmv", Name: "成交总额 GMV", TenantID: "retail",
		Versions:     []*domain.MetricVersion{v1, v2, v3},
		Dependencies: nil,
	}
}

func retailRefundRate() *domain.Metric {
	v1 := &domain.MetricVersion{
		ID: "rr-v1", Definition: "退款金额占成交总额比例（旧口径含取消单）",
		Formula: "refund_amount / gmv_v1", Owner: "王倩",
		EffectiveFrom: "2026-02-01T00:00:00Z", Status: "active",
		Value: 0.052, CalcGeneration: 1, UpdatedAt: "2026-11-30T08:00:00Z",
		Sources: map[string]domain.Source{},
	}
	v1.Sources = sources("refund_rate", v1)
	return &domain.Metric{
		ID: "refund_rate", Name: "退款率", TenantID: "retail",
		Versions: []*domain.MetricVersion{v1}, Dependencies: []string{"gmv"},
	}
}

func retailARPU() *domain.Metric {
	v1 := &domain.MetricVersion{
		ID: "arpu-v1", Definition: "每付费用户平均收入",
		Formula: "gmv / paying_users", Owner: "李航",
		EffectiveFrom: "2026-03-01T00:00:00Z", Status: "active",
		Value: 312.6, CalcGeneration: 1, UpdatedAt: "2026-11-30T08:00:00Z",
		Sources: map[string]domain.Source{},
	}
	v1.Sources = sources("arpu", v1)
	return &domain.Metric{
		ID: "arpu", Name: "付费用户平均收入 ARPU", TenantID: "retail",
		Versions: []*domain.MetricVersion{v1}, Dependencies: []string{"gmv"},
	}
}

func financeNPLRatio() *domain.Metric {
	v1 := &domain.MetricVersion{
		ID: "npl-v1", Definition: "逾期 30 天以上贷款余额占比",
		Formula: "overdue_30_balance / total_loan_balance", Owner: "赵睿",
		EffectiveFrom: "2026-01-01T00:00:00Z", Status: "superseded",
		Value: 0.018, CalcGeneration: 1, UpdatedAt: "2026-06-30T08:00:00Z",
	}
	v2 := &domain.MetricVersion{
		ID: "npl-v2", Definition: "逾期 90 天以上贷款余额占比（监管口径）",
		Formula: "overdue_90_balance / total_loan_balance", Owner: "赵睿",
		EffectiveFrom: "2026-07-01T00:00:00Z", Status: "active",
		Value: 0.011, CalcGeneration: 2, UpdatedAt: "2026-11-30T08:00:00Z",
	}
	for _, v := range []*domain.MetricVersion{v1, v2} {
		v.Sources = sources("npl_ratio", v)
	}
	return &domain.Metric{
		ID: "npl_ratio", Name: "不良贷款率", TenantID: "consumer-finance",
		Versions: []*domain.MetricVersion{v1, v2},
	}
}

func cloneUser(u *domain.User) *domain.User {
	cp := *u
	cp.Permissions = append([]string(nil), u.Permissions...)
	return &cp
}

func cloneMetric(m *domain.Metric) *domain.Metric {
	data, _ := json.Marshal(m)
	var out domain.Metric
	_ = json.Unmarshal(data, &out)
	return &out
}
