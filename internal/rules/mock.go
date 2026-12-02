package rules

func MockEvents() []Event {
	return []Event{
		{
			ID: "EVT-1001", Name: "大额 VIP 订单", Description: "金额 1680 元，VIP 客户从华东小程序下单",
			Type: "order.created",
			Fields: map[string]any{
				"amount": 1680, "customer_tier": "VIP", "region": "华东",
				"channel": "小程序", "status": "待付款", "content": "客户备注加急",
			},
			Tags: []string{"高价值", "应命中"},
		},
		{
			ID: "EVT-1002", Name: "普通官网订单", Description: "金额 320 元，普通客户的常规订单",
			Type: "order.created",
			Fields: map[string]any{
				"amount": 320, "customer_tier": "普通", "region": "华南",
				"channel": "官网", "status": "已完成", "content": "标准配送",
			},
			Tags: []string{"基准"},
		},
		{
			ID: "EVT-2001", Name: "三次支付失败", Description: "同一订单连续 3 次支付失败",
			Type: "payment.failed",
			Fields: map[string]any{
				"failure_count": 3, "amount": 899, "payment_method": "微信支付", "customer_tier": "黄金",
			},
			Tags: []string{"高风险", "应命中"},
		},
		{
			ID: "EVT-2002", Name: "首次支付失败", Description: "订单首次支付失败，可重试",
			Type: "payment.failed",
			Fields: map[string]any{
				"failure_count": 1, "amount": 128, "payment_method": "支付宝", "customer_tier": "普通",
			},
			Tags: []string{"边界值"},
		},
		{
			ID: "EVT-3001", Name: "超时 26 小时工单", Description: "客服工单等待 26 小时仍未响应",
			Type: "ticket.no_response",
			Fields: map[string]any{
				"waiting_hours": 26, "status": "待处理", "customer_tier": "VIP", "content": "物流破损投诉",
			},
			Tags: []string{"SLA 超时", "应命中"},
		},
		{
			ID: "EVT-3002", Name: "等待 8 小时工单", Description: "客服工单等待 8 小时，尚未超 SLA",
			Type: "ticket.no_response",
			Fields: map[string]any{
				"waiting_hours": 8, "status": "处理中", "customer_tier": "普通", "content": "发票问题",
			},
			Tags: []string{"边界值"},
		},
		{
			ID: "EVT-4001", Name: "库存告急 SKU", Description: "耳机 SKU 可售库存只剩 3 件",
			Type: "inventory.low",
			Fields: map[string]any{
				"stock": 3, "sku": "AUD-042", "warehouse": "上海仓",
			},
			Tags: []string{"补货预警", "应命中"},
		},
		{
			ID: "EVT-5001", Name: "新客户注册", Description: "新客户通过官网完成注册",
			Type: "customer.created",
			Fields: map[string]any{
				"customer_tier": "新客", "channel": "官网", "region": "华北",
			},
			Tags: []string{"增长"},
		},
	}
}
