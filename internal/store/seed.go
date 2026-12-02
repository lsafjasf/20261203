package store

import "prapproval/internal/domain"

const seedTime = "2026-12-01T09:00:00Z"

// DefaultSeed 返回本地 mock 演示数据：3 个预算家族、8 个目录物品、
// 3 名申请人与 6 名审批/备选人员。
func DefaultSeed() *Data {
	return &Data{
		BudgetVersions: []domain.BudgetVersion{
			{
				ID: "BG-IT-2026-v1", BudgetID: "BG-IT-2026", Name: "信息技术预算",
				Period: "2026-Q4", Version: 1, TotalCents: 30_000_000, Currency: "CNY",
				Active: true, Note: "四季度 IT 设备与耗材预算", CreatedAt: seedTime,
			},
			{
				ID: "BG-RD-2026-v1", BudgetID: "BG-RD-2026", Name: "研发费用预算",
				Period: "2026-Q4", Version: 1, TotalCents: 50_000_000, Currency: "CNY",
				Active: true, Note: "研发工具与测试设备", CreatedAt: seedTime,
			},
			{
				ID: "BG-OFF-2026-v1", BudgetID: "BG-OFF-2026", Name: "行政办公预算",
				Period: "2026-Q4", Version: 1, TotalCents: 12_000_000, Currency: "CNY",
				Active: true, Note: "办公家具与日常耗材", CreatedAt: seedTime,
			},
		},
		Catalog: []domain.CatalogItem{
			{SKU: "SKU-LAPTOP-P1", Name: "笔记本电脑（研发标配）", Category: "it_equipment", Unit: "台", PriceCents: 1_299_900, MarketRefCents: 1_250_000, Active: true},
			{SKU: "SKU-MON-27", Name: "27 英寸 4K 显示器", Category: "it_equipment", Unit: "台", PriceCents: 249_900, MarketRefCents: 239_900, Active: true},
			{SKU: "SKU-SRV-R7", Name: "机架式服务器 R7", Category: "it_equipment", Unit: "台", PriceCents: 4_999_900, MarketRefCents: 4_200_000, Active: true},
			{SKU: "SKU-KB-MECH", Name: "机械键盘", Category: "it_accessory", Unit: "个", PriceCents: 59_900, MarketRefCents: 54_900, Active: true},
			{SKU: "SKU-MOUSE-WL", Name: "无线鼠标", Category: "it_accessory", Unit: "个", PriceCents: 12_900, MarketRefCents: 11_900, Active: true},
			{SKU: "SKU-CHAIR-ERG", Name: "人体工学椅", Category: "office_furniture", Unit: "把", PriceCents: 189_900, MarketRefCents: 175_000, Active: true},
			{SKU: "SKU-DESK-STAND", Name: "升降办公桌", Category: "office_furniture", Unit: "张", PriceCents: 269_900, MarketRefCents: 269_900, Active: true},
			{SKU: "SKU-PAPER-A4", Name: "A4 复印纸（500 张/包）", Category: "office_supply", Unit: "包", PriceCents: 2_500, MarketRefCents: 2_400, Active: true},
		},
		Roster: domain.RosterFile{
			Roles: []domain.Role{
				{Role: "dept_manager", Label: "部门经理", Order: 10},
				{Role: "it_director", Label: "IT 负责人", Order: 20},
				{Role: "finance", Label: "财务审核", Order: 30},
				{Role: "cfo", Label: "财务总监", Order: 40},
			},
			People: []domain.Person{
				{ID: "u_chen", Name: "陈晨", Department: "研发部", Kind: "applicant"},
				{ID: "u_liu", Name: "刘洋", Department: "市场部", Kind: "applicant"},
				{ID: "u_wu", Name: "吴迪", Department: "行政部", Kind: "applicant"},
				{ID: "u_zhang", Name: "张敏", Department: "研发部", Kind: "approver"},
				{ID: "u_zhao", Name: "赵磊", Department: "信息技术部", Kind: "approver"},
				{ID: "u_sun", Name: "孙杰", Department: "信息技术部", Kind: "approver"},
				{ID: "u_li", Name: "李伟", Department: "财务部", Kind: "approver"},
				{ID: "u_zhou", Name: "周琴", Department: "财务部", Kind: "approver"},
				{ID: "u_wang", Name: "王芳", Department: "财务部", Kind: "approver"},
			},
			Assignments: map[string]string{
				"dept_manager": "u_zhang",
				"it_director":  "u_zhao",
				"finance":      "u_li",
				"cfo":          "u_wang",
			},
		},
		Events: []domain.Event{
			{ID: "EVT-SEED-0001", At: seedTime, Type: "system.seeded", Message: "本地 mock 种子数据已加载：预算版本、物品目录、审批名册"},
		},
		Seq: map[string]int{},
	}
}
