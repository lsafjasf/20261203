package main

import "slices"

var fieldCatalog = []FieldDef{
	{
		Key: "industry", Label: "所属行业", Type: "enum", Permission: "materials.read",
		Operators:   []string{"eq", "neq", "in"},
		Options:     []string{"SaaS", "制造", "医疗", "金融", "教育", "物流", "能源", "电商", "传媒", "咨询"},
		Description: "企业主营行业",
	},
	{
		Key: "region", Label: "所在区域", Type: "enum", Permission: "materials.read",
		Operators:   []string{"eq", "neq", "in"},
		Options:     []string{"华东", "华南", "华北", "西南", "华中", "海外"},
		Description: "主要经营区域",
	},
	{
		Key: "employees", Label: "员工规模", Type: "number", Permission: "materials.read",
		Operators: []string{"eq", "gt", "gte", "lt", "lte"}, Unit: "人",
		Description: "当前在职员工人数",
	},
	{
		Key: "revenue", Label: "年度收入", Type: "number", Permission: "finance.read",
		Operators: []string{"eq", "gt", "gte", "lt", "lte"}, Unit: "万元",
		Description: "上一完整财年收入",
	},
	{
		Key: "health", Label: "账户健康度", Type: "number", Permission: "success.read",
		Operators: []string{"eq", "gt", "gte", "lt", "lte"}, Unit: "分",
		Description: "最近一期成功团队评分",
	},
	{
		Key: "lastActiveDays", Label: "最近活跃", Type: "number", Permission: "activity.read",
		Operators: []string{"eq", "gt", "gte", "lt", "lte"}, Unit: "天前",
		Description: "距最后一次产品活跃的天数",
	},
	{
		Key: "owner", Label: "负责人", Type: "enum", Permission: "owner.read",
		Operators:   []string{"eq", "neq", "in"},
		Options:     []string{"周宁", "林然", "陈默", "苏晴"},
		Description: "当前客户负责人",
	},
	{
		Key: "status", Label: "客户状态", Type: "enum", Permission: "materials.read",
		Operators:   []string{"eq", "neq", "in"},
		Options:     []string{"重点客户", "跟进中", "流失风险", "已成交", "潜客"},
		Description: "CRM 客户生命周期状态",
	},
}

var viewer = Viewer{
	ID:       "analyst_lin",
	Name:     "林然",
	Role:     "客户分析员",
	Initials: "LR",
	Permissions: []string{
		"materials.read", "finance.read", "success.read", "activity.read", "owner.read",
	},
}

var operatorLabels = map[string]string{
	"eq":  "等于",
	"neq": "不等于",
	"in":  "属于任一",
	"gt":  "大于",
	"gte": "大于等于",
	"lt":  "小于",
	"lte": "小于等于",
}

func fieldByKey(key string) (FieldDef, bool) {
	idx := slices.IndexFunc(fieldCatalog, func(f FieldDef) bool { return f.Key == key })
	if idx < 0 {
		return FieldDef{}, false
	}
	return fieldCatalog[idx], true
}

func fieldLabel(key string) string {
	if f, ok := fieldByKey(key); ok {
		return f.Label
	}
	return key
}
