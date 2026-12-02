package retro

import (
	"fmt"
	"time"
)

func SeedState(now time.Time) State {
	now = now.UTC()
	stamp := now.Format(time.RFC3339)
	state := State{
		SchemaVersion: SchemaVersion,
		Revision:      1,
		UpdatedAt:     stamp,
		Incident: Incident{
			ID:          "INC-2026-1202",
			Title:       "支付回调积压与重复扣款风险",
			Severity:    "SEV-1",
			Status:      "复盘中",
			StartedAt:   "2026-12-02T09:12:00+08:00",
			Summary:     "支付服务连接池饱和，回调队列积压；账务补偿链路出现重复处理风险。",
			ReviewOwner: "林澜",
		},
		Services: []ServiceNode{
			{ID: "edge-gateway", Label: "边缘网关"},
			{ID: "checkout-api", Label: "收银台 API"},
			{ID: "payment-api", Label: "支付服务"},
			{ID: "payment-db", Label: "支付主库"},
			{ID: "ledger-service", Label: "账务服务"},
			{ID: "billing-worker", Label: "计费 Worker"},
			{ID: "ops-console", Label: "运营控制台"},
		},
		Dependencies: []Dependency{
			{From: "edge-gateway", To: "checkout-api"},
			{From: "checkout-api", To: "payment-api"},
			{From: "ops-console", To: "payment-api"},
			{From: "payment-api", To: "payment-db"},
			{From: "payment-api", To: "ledger-service"},
			{From: "billing-worker", To: "ledger-service"},
		},
		Timeline: []TimelineEvent{
			{
				ID: "T1", OccurredAt: "2026-12-02T09:12:00+08:00",
				Title:       "连接池耗尽告警",
				Detail:      "支付主库连接池使用率达到 100%，支付服务 P99 延迟升至 8.4s，回调队列开始积压。",
				EvidenceIDs: []string{"E1", "E2"}, Version: 1, Review: Review{Status: ReviewDraft},
			},
			{
				ID: "T2", OccurredAt: "2026-12-02T09:18:00+08:00",
				Title:       "支付服务发布 v3.18.2",
				Detail:      "发布将回调批处理并发从 8 调整为 32，变更单在发布前 11 分钟获批。",
				EvidenceIDs: []string{"E2", "E4"}, Version: 1, Review: Review{Status: ReviewDraft},
			},
			{
				ID: "T3", OccurredAt: "2026-12-02T09:26:00+08:00",
				Title:       "链路追踪出现慢查询扇出",
				Detail:      "Trace 显示同一批回调在账务服务触发大量串行查询，支付服务连接等待时间同步上升。",
				EvidenceIDs: []string{"E3", "E5"}, Version: 1, Review: Review{Status: ReviewDraft},
			},
			{
				ID: "T4", OccurredAt: "2026-12-02T09:41:00+08:00",
				Title:       "回滚并限流回调消费",
				Detail:      "09:39 回滚至 v3.18.1；09:41 将回调消费并发降至 6，队列积压开始回落。",
				EvidenceIDs: []string{"E2"}, Version: 1, Review: Review{Status: ReviewDraft},
			},
		},
		Hypotheses: []Hypothesis{
			{
				ID: "H1", Statement: "v3.18.2 提高回调并发，导致支付连接池饱和并阻塞回调队列。",
				Confidence: "high", SupportingEvidenceIDs: []string{"E1", "E2", "E4"},
				ConflictingEvidenceIDs: []string{"E3", "E5"}, Version: 1,
				Review: Review{Status: ReviewDraft},
			},
			{
				ID: "H2", Statement: "账务查询扇出叠加缓存击穿，放大了支付连接占用与处理延迟。",
				Confidence: "medium", SupportingEvidenceIDs: []string{"E3", "E5"},
				ConflictingEvidenceIDs: []string{"E1"}, Version: 1,
				Review: Review{Status: ReviewDraft},
			},
			{
				ID: "H3", Statement: "上游重试策略在超时后放大流量，但并非本次积压的首因。",
				Confidence: "low", SupportingEvidenceIDs: []string{},
				ConflictingEvidenceIDs: []string{"E1", "E2"}, Version: 1,
				Review: Review{Status: ReviewDraft},
			},
		},
		Evidence: []Evidence{
			{
				ID: "E1", Title: "连接池饱和度持续 100%", Detail: "09:12 至 09:37 支付主库活跃连接保持 200/200，等待队列峰值 1,842。",
				Source: "metrics", SourceVersion: 118, ObservedAt: "2026-12-02T09:12:00+08:00",
				RecordedAt: "2026-12-02T09:13:00+08:00", Supports: []string{"H1"}, Contradicts: []string{"H2"},
				TimelineRefs: []string{"T1"}, AffectedNodes: []string{"payment-api", "payment-db"},
				Status: EvidenceActive, Version: 1,
			},
			{
				ID: "E2", Title: "发布与告警时间高度重合", Detail: "v3.18.2 于 09:18 完成发布，连接池等待队列在 09:20 后快速抬升。",
				Source: "deploy", SourceVersion: 42, ObservedAt: "2026-12-02T09:22:00+08:00",
				RecordedAt: "2026-12-02T09:23:00+08:00", Supports: []string{"H1"}, Contradicts: []string{"H3"},
				TimelineRefs: []string{"T1", "T2", "T4"}, AffectedNodes: []string{"payment-api"},
				Status: EvidenceActive, Version: 1,
			},
			{
				ID: "E3", Title: "慢查询时间早于发布 14 分钟", Detail: "支付主库在同发布前已出现 3 次 5s 以上慢查询，但当时连接池仍有空闲。",
				Source: "database", SourceVersion: 9, ObservedAt: "2026-12-02T09:04:00+08:00",
				RecordedAt: "2026-12-02T09:28:00+08:00", Supports: []string{"H2"}, Contradicts: []string{"H1"},
				TimelineRefs: []string{"T3"}, AffectedNodes: []string{"payment-db"},
				Status: EvidenceActive, Version: 1,
			},
			{
				ID: "E4", Title: "变更单参数审阅记录", Detail: "变更审阅仅检查了并发上限，没有评估连接池容量；发布后错误率未变化。",
				Source: "change", SourceVersion: 7, ObservedAt: "2026-12-02T09:10:00+08:00",
				RecordedAt: "2026-12-02T09:30:00+08:00", Supports: []string{"H1"}, Contradicts: []string{"H3"},
				TimelineRefs: []string{"T2"}, AffectedNodes: []string{"payment-api"},
				Status: EvidenceActive, Version: 1,
			},
			{
				ID: "E5", Title: "账务查询扇出 47 次/回调", Detail: "单个回调在账务服务产生最多 47 次串行查询，缓存 miss 率 91%。",
				Source: "traces", SourceVersion: 31, ObservedAt: "2026-12-02T09:26:00+08:00",
				RecordedAt: "2026-12-02T09:31:00+08:00", Supports: []string{"H2"}, Contradicts: []string{"H1"},
				TimelineRefs: []string{"T3"}, AffectedNodes: []string{"ledger-service"},
				Status: EvidenceActive, Version: 1,
			},
		},
		Owners: []OwnerAssignment{
			{
				ID: "H1", TargetKind: "hypothesis", TargetID: "H1", Name: "陈默", Role: "SRE 值班负责人",
				UpdatedAt: stamp, Version: 1, Review: Review{Status: ReviewDraft},
			},
			{
				ID: "H2", TargetKind: "hypothesis", TargetID: "H2", Name: "周宁", Role: "支付后端负责人",
				UpdatedAt: stamp, Version: 1, Review: Review{Status: ReviewDraft},
			},
			{
				ID: "T4", TargetKind: "timeline", TargetID: "T4", Name: "林澜", Role: "事故指挥官",
				UpdatedAt: stamp, Version: 1, Review: Review{Status: ReviewDraft},
			},
		},
		Actions: []ActionItem{
			{
				ID: "A1", Title: "补充连接池饱和度与回调队列联动告警", Detail: "在达到 80% 前预警，并将队列积压速率纳入值班手册。",
				Owner: "陈默", DueDate: "2026-12-09", Status: "进行中", HypothesisID: "H1",
				CreatedAt: stamp, Version: 1, Review: Review{Status: ReviewDraft},
			},
			{
				ID: "A2", Title: "核对重复扣款并建立补偿台账", Detail: "对所有 v3.18.2 窗口内回调执行幂等键核对，异常项进入人工补偿。",
				Owner: "林澜", DueDate: "2026-12-05", Status: "待开始", HypothesisID: "H1",
				CreatedAt: stamp, Version: 1, Review: Review{Status: ReviewDraft},
			},
		},
		SourceClaims: []SourceClaim{
			{Source: "metrics", Version: 118, AffectedNodes: []string{"payment-api", "payment-db"}, EvidenceID: "E1", UpdatedAt: stamp},
			{Source: "deploy", Version: 42, AffectedNodes: []string{"payment-api"}, EvidenceID: "E2", UpdatedAt: stamp},
			{Source: "database", Version: 9, AffectedNodes: []string{"payment-db"}, EvidenceID: "E3", UpdatedAt: stamp},
			{Source: "change", Version: 7, AffectedNodes: []string{"payment-api"}, EvidenceID: "E4", UpdatedAt: stamp},
			{Source: "traces", Version: 31, AffectedNodes: []string{"ledger-service"}, EvidenceID: "E5", UpdatedAt: stamp},
		},
	}
	recalculateAffectedNodes(&state)

	seedApprovals := []struct {
		kind, id, by, note string
	}{
		{"hypothesis", "H1", "林澜", "主要故障链已由发布记录与连接池指标交叉验证。"},
		{"timeline", "T4", "林澜", "处置时间点与回滚记录一致。"},
		{"owner", "H1", "林澜", "由 SRE 值班负责人跟进连接池治理。"},
		{"action", "A1", "林澜", "告警改造纳入下周可靠性迭代。"},
	}
	for i, item := range seedApprovals {
		if err := approveExisting(&state, item.kind, item.id, item.by, item.note, now.Add(time.Duration(i+1)*time.Minute)); err != nil {
			panic(fmt.Sprintf("seed approval: %v", err))
		}
	}
	state.Revision = 1
	return state
}
