package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

func SeedDemoData(store *Store, masker *Masker) error {
	if strings.EqualFold(os.Getenv("SEED_DEMO"), "false") {
		return nil
	}
	traces := demoTraceChain(time.Now().UTC())
	for i := range traces {
		if _, exists := store.GetTrace(traces[i].ID); exists {
			continue
		}
		candidate := cloneTrace(traces[i])
		correlations, err := masker.MaskTrace(&candidate)
		if err != nil {
			return fmt.Errorf("mask demo trace %s: %w", traces[i].ID, err)
		}
		if err := store.AddTrace(candidate, correlations); err != nil {
			return fmt.Errorf("store demo trace %s: %w", traces[i].ID, err)
		}
	}
	return nil
}

func demoTraceChain(now time.Time) []Trace {
	return []Trace{
		{
			ID:          "trc_9f2a71c4d8",
			Name:        "客服工单智能分派",
			Status:      "failed",
			StartedAt:   now.Add(-7 * time.Minute),
			DurationMS:  2840,
			Model:       "gpt-4.1",
			Environment: "production",
			Spans: []Span{
				{
					ID:         "spn_9f2a71c4_01",
					TraceID:    "trc_9f2a71c4d8",
					Name:       "agent.plan",
					Kind:       "chain",
					Status:     "ok",
					StartedAt:  now.Add(-7 * time.Minute),
					DurationMS: 620,
					Model:      "gpt-4.1",
					Prompt:     "你是客服分派代理。请识别用户诉求并调用客户查询工具。用户：林雨，邮箱 lin.yu@example.com，手机 13800138000。",
					Output:     "已识别为退款进度查询，准备调用 crm.get_customer。",
					Tokens:     TokenUsage{Input: 312, Output: 84},
					Attributes: map[string]any{"tenant": "support-prod", "channel": "web"},
				},
				{
					ID:         "spn_9f2a71c4_02",
					TraceID:    "trc_9f2a71c4d8",
					ParentID:   "spn_9f2a71c4_01",
					Name:       "tool.crm.get_customer",
					Kind:       "tool",
					Status:     "failed",
					StartedAt:  now.Add(-7*time.Minute + 650*time.Millisecond),
					DurationMS: 1430,
					Prompt:     "查询客户：姓名：林雨，手机号：13800138000，身份证 110101199003077777。CRM api_key=sk-demo9f2a7c61b8d34e5f6g7h。",
					Output:     "CRM gateway returned 401",
					Error:      "tool credential expired: 401 invalid_token",
					Tokens:     TokenUsage{Input: 188, Output: 22},
					Tool: &ToolCall{
						Name: "crm.get_customer",
						Arguments: map[string]any{
							"customer_ref":  "CUS-88213",
							"authorization": "Bearer live-crm-9e2a71f83c4d5e6f7a8b",
							"tool_credentials": map[string]any{
								"client_id":     "crm-support-prod",
								"client_secret": "crm_sec_7f31d9a06b4e2c8f",
							},
						},
					},
					Attributes: map[string]any{"http.status_code": 401, "tool.name": "crm.get_customer", "retry.count": 2},
				},
				{
					ID:         "spn_9f2a71c4_03",
					TraceID:    "trc_9f2a71c4d8",
					ParentID:   "spn_9f2a71c4_01",
					Name:       "agent.fallback",
					Kind:       "llm",
					Status:     "failed",
					StartedAt:  now.Add(-7*time.Minute + 2120*time.Millisecond),
					DurationMS: 610,
					Model:      "gpt-4.1-mini",
					Prompt:     "工具调用失败，请给用户一个保守的回复。用户手机：13800138000。",
					Output:     "暂时无法查询您的工单，请稍后重试。",
					Error:      "downstream tool unavailable",
					Tokens:     TokenUsage{Input: 101, Output: 31},
				},
			},
		},
		{
			ID:          "trc_51bc31de62",
			Name:        "账单争议摘要",
			Status:      "ok",
			StartedAt:   now.Add(-18 * time.Minute),
			DurationMS:  1890,
			Model:       "claude-sonnet-4",
			Environment: "production",
			Spans: []Span{
				{
					ID:         "spn_51bc31de_01",
					TraceID:    "trc_51bc31de62",
					Name:       "retrieval.billing_policy",
					Kind:       "retrieval",
					Status:     "ok",
					StartedAt:  now.Add(-18 * time.Minute),
					DurationMS: 340,
					Output:     "命中 3 条退款争议政策片段。",
					Tokens:     TokenUsage{Input: 402, Output: 0},
				},
				{
					ID:         "spn_51bc31de_02",
					TraceID:    "trc_51bc31de62",
					ParentID:   "spn_51bc31de_01",
					Name:       "llm.dispute_summary",
					Kind:       "llm",
					Status:     "ok",
					StartedAt:  now.Add(-18*time.Minute + 350*time.Millisecond),
					DurationMS: 1540,
					Model:      "claude-sonnet-4",
					Prompt:     "请总结账单争议。客户姓名：周宁，邮箱 zhou.ning@example.com，电话 13912345678。订单号 INV-2026-8841。",
					Output:     "客户对 11 月订阅费用提出异议，建议进入人工复核。",
					Tokens:     TokenUsage{Input: 928, Output: 146},
					Tool: &ToolCall{
						Name: "billing.lookup",
						Arguments: map[string]any{
							"invoice_id": "INV-2026-8841",
							"api_key":    "billing_demo_key_4fa8e1d29c",
						},
					},
					Attributes: map[string]any{"tenant": "billing-prod", "policy.version": "2026.11"},
				},
			},
		},
		{
			ID:          "trc_7dd10a2e91",
			Name:        "知识库问答编排",
			Status:      "failed",
			StartedAt:   now.Add(-34 * time.Minute),
			DurationMS:  12120,
			Model:       "gpt-4.1",
			Environment: "production",
			Spans: []Span{
				{
					ID:         "spn_7dd10a2e_01",
					TraceID:    "trc_7dd10a2e91",
					Name:       "retrieval.hybrid_search",
					Kind:       "retrieval",
					Status:     "ok",
					StartedAt:  now.Add(-34 * time.Minute),
					DurationMS: 910,
					Output:     "召回 8 个知识片段。",
					Tokens:     TokenUsage{Input: 610, Output: 0},
				},
				{
					ID:         "spn_7dd10a2e_02",
					TraceID:    "trc_7dd10a2e91",
					ParentID:   "spn_7dd10a2e_01",
					Name:       "llm.answer",
					Kind:       "llm",
					Status:     "failed",
					StartedAt:  now.Add(-34*time.Minute + 920*time.Millisecond),
					DurationMS: 11210,
					Model:      "gpt-4.1",
					Prompt:     "基于知识片段回答客户问题。客户：陈默，邮箱 chen.mo@example.com。内部检索 token=retrieval_live_0f8b7c6d5e4a3210。",
					Output:     "",
					Error:      "upstream timeout: deadline exceeded after 11s",
					Tokens:     TokenUsage{Input: 6842, Output: 0},
					Attributes: map[string]any{"retry.count": 3, "upstream": "azure-openai"},
				},
			},
		},
		{
			ID:          "trc_32e8b1f04a",
			Name:        "销售线索富化",
			Status:      "ok",
			StartedAt:   now.Add(-51 * time.Minute),
			DurationMS:  2260,
			Model:       "gemini-2.5-pro",
			Environment: "staging",
			Spans: []Span{
				{
					ID:         "spn_32e8b1f0_01",
					TraceID:    "trc_32e8b1f04a",
					Name:       "tool.enrich_lead",
					Kind:       "tool",
					Status:     "ok",
					StartedAt:  now.Add(-51 * time.Minute),
					DurationMS: 1100,
					Prompt:     "富化销售线索。邮箱 sales.lead@example.com，联系电话 13700001111。",
					Output:     "已补充公司规模与行业标签。",
					Tokens:     TokenUsage{Input: 244, Output: 96},
					Tool: &ToolCall{
						Name: "clearbit.enrich",
						Arguments: map[string]any{
							"email": "sales.lead@example.com",
							"tool_credentials": map[string]any{
								"access_token": "cb_live_31d4f7a90e2c8b65",
							},
						},
					},
				},
				{
					ID:         "spn_32e8b1f0_02",
					TraceID:    "trc_32e8b1f04a",
					ParentID:   "spn_32e8b1f0_01",
					Name:       "llm.score_lead",
					Kind:       "llm",
					Status:     "ok",
					StartedAt:  now.Add(-51*time.Minute + 1110*time.Millisecond),
					DurationMS: 1140,
					Model:      "gemini-2.5-pro",
					Prompt:     "根据富化结果给线索打分。联系人：林雨，电话：13800138000。",
					Output:     "{\"score\": 86, \"segment\": \"enterprise\"}",
					Tokens:     TokenUsage{Input: 522, Output: 38},
				},
			},
		},
		{
			ID:          "trc_c14d9b8270",
			Name:        "合同条款审查",
			Status:      "failed",
			StartedAt:   now.Add(-73 * time.Minute),
			DurationMS:  3380,
			Model:       "gpt-4.1",
			Environment: "production",
			Spans: []Span{
				{
					ID:         "spn_c14d9b82_01",
					TraceID:    "trc_c14d9b8270",
					Name:       "llm.contract_review",
					Kind:       "llm",
					Status:     "failed",
					StartedAt:  now.Add(-73 * time.Minute),
					DurationMS: 3380,
					Model:      "gpt-4.1",
					Prompt:     "审查合同风险。签署人：王莉，邮箱 wang.li@example.com，手机 13655556666。合同访问密钥 api_key=contract_demo_8b7a2f9c4e1d。",
					Output:     "",
					Error:      "output validation failed: risk_level missing",
					Tokens:     TokenUsage{Input: 4280, Output: 211},
					Attributes: map[string]any{"guardrail": "strict-json", "document.pages": 18},
				},
			},
		},
		{
			ID:          "trc_1a60cc735e",
			Name:        "售后工单自动归档",
			Status:      "running",
			StartedAt:   now.Add(-1 * time.Minute),
			DurationMS:  860,
			Model:       "gpt-4.1-mini",
			Environment: "production",
			Spans: []Span{
				{
					ID:         "spn_1a60cc73_01",
					TraceID:    "trc_1a60cc735e",
					Name:       "agent.classify_ticket",
					Kind:       "llm",
					Status:     "running",
					StartedAt:  now.Add(-1 * time.Minute),
					DurationMS: 860,
					Model:      "gpt-4.1-mini",
					Prompt:     "归类售后工单。用户：赵启，邮箱 zhao.qi@example.com。",
					Output:     "",
					Tokens:     TokenUsage{Input: 186, Output: 0},
				},
			},
		},
	}
}
