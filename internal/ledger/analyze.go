package ledger

import "strings"

// riskApplies 判断一条历史风险是否仍适用于依赖的当前版本。
func riskApplies(r HistoricalRisk, currentVersion string) bool {
	if r.Status != "open" {
		return false
	}
	if r.FixedIn != "" {
		return compareSemver(currentVersion, r.FixedIn) < 0
	}
	if r.AffectedUpTo != "" {
		return versionLessEqual(currentVersion, r.AffectedUpTo)
	}
	return true
}

// evaluateRow 计算单个“应用 × 依赖”映射行的合规结论。
// 关键不变量：许可证缺失 => unknown，永远不会产出 pass。
func evaluateRow(app App, m Mapping, dep *Dependency, risks []HistoricalRisk, mock *MockProvider) RowResult {
	res := RowResult{
		AppID:    app.ID,
		DepName:  m.DepName,
		Relation: m.Relation,
		Path:     append([]string(nil), m.Path...),
		Depth:    m.Depth,
		Status:   StatusPass,
		Reasons:  []string{},
	}
	if dep == nil {
		res.Status = StatusUnknown
		res.Reasons = append(res.Reasons, "依赖目录中缺少该依赖记录")
		return res
	}

	// 规则 1：许可证缺失（nil 或 SPDX 为空）-> 未知，而不是通过。
	if dep.License == nil || strings.TrimSpace(dep.License.SPDX) == "" {
		res.Status = StatusUnknown
		res.Reasons = append(res.Reasons, "缺少许可证信息（SPDX 为空），合规状态为未知")
		return res
	}

	// 规则 2：本地 mock 提供的许可证异常。
	anomalies := mock.MatchAnomalies(app, *dep)
	for _, a := range anomalies {
		res.Reasons = append(res.Reasons, "许可证异常 "+a.Code+"："+a.Title)
		res.Status = StatusRisk
	}

	// 规则 3：仍适用于当前版本的未决历史风险。
	for _, r := range risks {
		if r.DepName != dep.Name || !riskApplies(r, dep.Version) {
			continue
		}
		res.Reasons = append(res.Reasons, "历史风险 "+r.ID+"（"+r.Severity+"）："+r.Title)
		res.Status = StatusRisk
	}

	if len(res.Reasons) == 0 {
		lic := dep.License.SPDX
		if dep.License.Version != "" {
			lic += " " + dep.License.Version
		}
		res.Reasons = append(res.Reasons, "许可证 "+lic+" 已知，且无命中异常或未决风险")
	}
	return res
}

// aggregateStatus 按 risk > unknown > pass 聚合应用级状态。
func aggregateStatus(rows []RowResult) string {
	hasUnknown, hasRisk := false, false
	for _, r := range rows {
		switch r.Status {
		case StatusRisk:
			hasRisk = true
		case StatusUnknown:
			hasUnknown = true
		}
	}
	switch {
	case hasRisk:
		return StatusRisk
	case hasUnknown:
		return StatusUnknown
	default:
		return StatusPass
	}
}

// buildReport 为单个应用重算完整报告（仅在导入或该应用受升级影响时调用）。
func buildReport(app App, mappings []Mapping, deps map[string]*Dependency, risks []HistoricalRisk, mock *MockProvider, at string) *AppReport {
	report := &AppReport{AppID: app.ID, ComputedAt: at, Rows: []RowResult{}}
	counts := StatusCounts{}
	for _, m := range mappings {
		if m.AppID != app.ID {
			continue
		}
		row := evaluateRow(app, m, deps[m.DepName], risks, mock)
		report.Rows = append(report.Rows, row)
		switch row.Status {
		case StatusPass:
			counts.Pass++
		case StatusUnknown:
			counts.Unknown++
		case StatusRisk:
			counts.Risk++
		}
		if m.Relation == RelationDirect {
			counts.Direct++
		} else {
			counts.Transitive++
		}
	}
	report.Counts = counts
	report.Status = aggregateStatus(report.Rows)
	return report
}

// affectedAppsForDep 返回依赖图中映射了指定依赖的全部应用 ID（受影响应用集合）。
func affectedAppsForDep(mappings []Mapping, depName string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range mappings {
		if m.DepName == depName && !seen[m.AppID] {
			seen[m.AppID] = true
			out = append(out, m.AppID)
		}
	}
	return out
}

// statusMap 返回 appID -> 聚合状态，用于升级前后对比。
func statusMap(reports map[string]*AppReport) map[string]string {
	out := map[string]string{}
	for id, r := range reports {
		if r != nil {
			out[id] = r.Status
		}
	}
	return out
}
