package store

import (
	"rulecraft/internal/rules"
)

func (store *Store) seed() {
	now := rules.Now()
	store.rules = []rules.Rule{
		{
			ID: "rule-order-vip", Name: "大额 VIP 订单优先跟进",
			Description: "当订单金额超过 1000 元且客户等级为 VIP 时，通知客服主管优先跟进",
			Status:      rules.StatusEnabled, Priority: 80, Version: 1, CreatedAt: now, UpdatedAt: now,
			Trigger: rules.Trigger{Event: "order.created", EventLabel: "订单创建", Conditions: []rules.Condition{
				{Field: "amount", Label: "订单金额", Operator: "gt", Value: "1000", Unit: "元"},
				{Field: "customer_tier", Label: "客户等级", Operator: "eq", Value: "VIP"},
			}},
			Action: rules.Action{Type: "notify", Target: "客服主管", Detail: "通知客服主管优先跟进"},
		},
		{
			ID: "rule-payment-fail", Name: "支付多次失败升级",
			Description: "当支付连续 3 次失败时，升级为 P1 高优先级工单",
			Status:      rules.StatusEnabled, Priority: 90, Version: 1, CreatedAt: now, UpdatedAt: now,
			Trigger: rules.Trigger{Event: "payment.failed", EventLabel: "支付失败", Conditions: []rules.Condition{
				{Field: "failure_count", Label: "连续失败次数", Operator: "gte", Value: "3", Unit: "次"},
			}},
			Action: rules.Action{Type: "escalate", Target: "P1 高优先级工单", Detail: "升级为 P1 高优先级工单"},
		},
		{
			ID: "rule-ticket-sla", Name: "工单超时转售后",
			Description: "当工单超过 24 小时未响应时，分配给售后组",
			Status:      rules.StatusEnabled, Priority: 70, Version: 1, CreatedAt: now, UpdatedAt: now,
			Trigger: rules.Trigger{Event: "ticket.no_response", EventLabel: "工单超时未响应", Conditions: []rules.Condition{
				{Field: "waiting_hours", Label: "未响应时长", Operator: "gte", Value: "24", Unit: "小时"},
			}},
			Action: rules.Action{Type: "assign", Target: "售后组", Detail: "分配给售后组"},
		},
		{
			ID: "rule-stock-low", Name: "库存低于安全线预警",
			Description: "当库存低于 10 件时，通知采购组补货",
			Status:      rules.StatusEnabled, Priority: 60, Version: 1, CreatedAt: now, UpdatedAt: now,
			Trigger: rules.Trigger{Event: "inventory.low", EventLabel: "库存不足", Conditions: []rules.Condition{
				{Field: "stock", Label: "可售库存", Operator: "lt", Value: "10", Unit: "件"},
			}},
			Action: rules.Action{Type: "notify", Target: "采购组", Detail: "通知采购组补货"},
		},
		{
			ID: "rule-refund-review", Name: "退款财务复核",
			Description: "当退款金额超过 500 元时，通知财务组复核",
			Status:      rules.StatusStaged, Priority: 60, Version: 0, CreatedAt: now, UpdatedAt: now,
			Trigger: rules.Trigger{Event: "order.refunded", EventLabel: "订单退款", Conditions: []rules.Condition{
				{Field: "amount", Label: "订单金额", Operator: "gt", Value: "500", Unit: "元"},
			}},
			Action: rules.Action{Type: "notify", Target: "财务组", Detail: "通知财务组复核"},
		},
	}
	store.versions = make([]rules.VersionRecord, 0, 4)
	for _, rule := range store.rules {
		if rule.Status != rules.StatusEnabled {
			continue
		}
		store.versions = append(store.versions, rules.VersionRecord{
			ID: rules.NewID("ver"), RuleID: rule.ID, Version: rule.Version,
			EnabledAt: now, Rule: cloneRule(rule),
		})
	}
	store.hits = []rules.HitRecord{}
}
