package models

// MockCatalog is the in-process, file-free simulation of the upstream
// analytics service: metric cards, analysis conclusions, risk and decision
// candidates all live here.
func MockCatalog() ([]MetricCard, []AnalysisConclusion, []Risk, []DecisionItem) {
	metrics := []MetricCard{
		{ID: "m_revenue", Name: "季度营收", Value: 4820, Unit: "万元", Trend: "up", Target: 5200, Owner: "王敏", URL: "https://bi.example.com/metrics/revenue", Version: 3},
		{ID: "m_gross_margin", Name: "毛利率", Value: 31.5, Unit: "%", Trend: "down", Target: 34, Owner: "李峥", URL: "https://bi.example.com/metrics/gross-margin", Version: 2},
		{ID: "m_nps", Name: "客户净推荐值", Value: 42, Unit: "分", Trend: "up", Target: 45, Owner: "陈璐", URL: "https://bi.example.com/metrics/nps", Version: 1},
		{ID: "m_churn", Name: "客户流失率", Value: 6.8, Unit: "%", Trend: "down", Target: 5, Owner: "陈璐", URL: "https://bi.example.com/metrics/churn", Version: 4},
		{ID: "m_cash", Name: "经营现金流", Value: 760, Unit: "万元", Trend: "flat", Target: 900, Owner: "赵鹏", URL: "https://bi.example.com/metrics/cash", Version: 2},
	}

	conclusions := []AnalysisConclusion{
		{
			ID: "c_growth_gap", Title: "营收增长未达季度目标",
			Summary:   "营收同比增长 8.4%，但低于季度目标 7.3 个百分点，缺口主要来自华东大客户续约延后。",
			MetricIDs: []string{"m_revenue", "m_churn"}, Owner: "王敏",
			URL: "https://bi.example.com/conclusions/growth-gap", Version: 2,
		},
		{
			ID: "c_margin_pressure", Title: "毛利率持续承压",
			Summary:   "毛利率环比下降 1.8 个百分点，原材料与履约成本上升是主要驱动因素。",
			MetricIDs: []string{"m_gross_margin"}, Owner: "李峥",
			URL: "https://bi.example.com/conclusions/margin-pressure", Version: 1,
		},
		{
			ID: "c_retention_mix", Title: "客户留存改善但结构分化",
			Summary:   "NPS 提升至 42 分，但中小客户流失率仍高于目标值，留存策略需要分层。",
			MetricIDs: []string{"m_nps", "m_churn"}, Owner: "陈璐",
			URL: "https://bi.example.com/conclusions/retention-mix", Version: 3,
		},
	}

	risks := []Risk{
		{
			ID: "r_renewal", Title: "大客户续约延期风险", Level: "high",
			Description: "华东两家头部客户续约推迟至下季度，可能造成约 380 万元营收缺口。",
			MetricIDs:   []string{"m_revenue", "m_churn"}, ConclusionIDs: []string{"c_growth_gap"},
			Owner: "王敏",
		},
		{
			ID: "r_cost", Title: "成本上行侵蚀利润", Level: "medium",
			Description: "若原材料价格维持当前水平，下季度毛利率可能再降 1 个百分点。",
			MetricIDs:   []string{"m_gross_margin"}, ConclusionIDs: []string{"c_margin_pressure"},
			Owner: "李峥",
		},
		{
			ID: "r_cash", Title: "现金流缓冲不足", Level: "medium",
			Description: "经营现金流低于目标 15.6%，叠加续约延期，短期资金调度空间有限。",
			MetricIDs:   []string{"m_cash", "m_revenue"}, ConclusionIDs: []string{"c_growth_gap"},
			Owner: "赵鹏",
		},
	}

	decisions := []DecisionItem{
		{
			ID: "d_renewal_plan", Title: "批准大客户续约专项方案",
			Proposal:  "组建续约专项组，给予头部客户阶梯折扣，目标本季度内完成两家续约。",
			Status:    "candidate",
			MetricIDs: []string{"m_revenue", "m_churn"}, ConclusionIDs: []string{"c_growth_gap"},
			Owner: "王敏", URL: "https://bi.example.com/decisions/renewal-plan", Version: 1,
		},
		{
			ID: "d_cost_program", Title: "启动成本优化专项",
			Proposal:  "重新谈判两家核心供应商合同，并优化履约路由，目标毛利率回升 1.5 个百分点。",
			Status:    "candidate",
			MetricIDs: []string{"m_gross_margin"}, ConclusionIDs: []string{"c_margin_pressure"},
			Owner: "李峥", URL: "https://bi.example.com/decisions/cost-program", Version: 1,
		},
		{
			ID: "d_retention_tier", Title: "上线分层客户留存策略",
			Proposal:  "对中小客户启用自动化预警与专属客服包，将流失率压降至 5% 目标以内。",
			Status:    "candidate",
			MetricIDs: []string{"m_nps", "m_churn"}, ConclusionIDs: []string{"c_retention_mix"},
			Owner: "陈璐", URL: "https://bi.example.com/decisions/retention-tier", Version: 2,
		},
	}

	return metrics, conclusions, risks, decisions
}
