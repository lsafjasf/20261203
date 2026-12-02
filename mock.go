package main

// mockChangeSources simulates an external change-source feed.
func mockChangeSources() []Change {
	return []Change{
		{ID: "POL-2026-001", Title: "客户数据保留期限调整", Source: "mock:regulatory-feed", Roles: []string{"合规专员", "客服主管"}},
		{ID: "POL-2026-002", Title: "双人复核阈值下调", Source: "mock:regulatory-feed", Roles: []string{"财务审批员", "风控专员"}},
		{ID: "POL-2026-003", Title: "供应商准入新增尽调环节", Source: "mock:internal-bulletin", Roles: []string{"采购经理"}},
	}
}

// mockConfigSuggestions simulates a config recommendation service.
func mockConfigSuggestions() []map[string]string {
	return []map[string]string{
		{"role": "合规专员", "process": "数据保留审查", "config": "dms.retention.policy", "asset": "文档管理系统", "reason": "同类制度变更常用配置"},
		{"role": "财务审批员", "process": "付款复核", "config": "erp.approval.threshold", "asset": "ERP 系统", "reason": "阈值类变更高频配置"},
		{"role": "采购经理", "process": "供应商准入", "config": "srm.onboarding.flow", "asset": "供应商管理平台", "reason": "流程环节新增标准配置"},
	}
}

// seedMapping is the initial mapping version written on first boot.
func seedMapping() MappingStore {
	return MappingStore{
		Current: 1,
		Versions: []MappingVersion{{
			Version: 1,
			Note:    "初始映射",
			Entries: []MappingEntry{
				{Role: "合规专员", Process: "数据保留审查", Config: "dms.retention.policy", Asset: "文档管理系统"},
				{Role: "客服主管", Process: "数据保留审查", Config: "dms.retention.policy", Asset: "文档管理系统"},
				{Role: "客服主管", Process: "客户通知", Config: "crm.notification.template", Asset: "CRM 系统"},
				{Role: "财务审批员", Process: "付款复核", Config: "erp.approval.threshold", Asset: "ERP 系统"},
				{Role: "风控专员", Process: "付款复核", Config: "erp.approval.threshold", Asset: "ERP 系统"},
				{Role: "采购经理", Process: "供应商准入", Config: "", Asset: ""},
			},
		}},
	}
}
