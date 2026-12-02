// Package assign 实现合同分派核心逻辑：
// 同时考虑条款版本、审阅人容量与截止风险。
package assign

import (
	"cmp"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"contractdispatch/internal/domain"
	"contractdispatch/internal/mock"
	"contractdispatch/internal/store"
)

// Clock 便于测试注入时间。
type Clock func() time.Time

type Engine struct {
	store *store.Store
	now   Clock
	seq   atomic.Uint64

	// stateMu 串行化所有会改写共享聚合文件的操作，
	// 防止跨合同并发分派在“读-改-写”整个 JSON 文件时互相覆盖；
	// 合同级锁仍负责同一合同的分派语义。
	stateMu sync.Mutex
}

func NewEngine(st *store.Store, now Clock) *Engine {
	if now == nil {
		now = time.Now
	}
	return &Engine{store: st, now: now}
}

func (e *Engine) nextID(prefix string) string {
	return fmt.Sprintf("%s-%d-%d", prefix, e.now().UnixNano(), e.seq.Add(1))
}

// ParseInput 合同解析请求（模拟上游解析结果）。
type ParseInput struct {
	ContractID string
	Name       string
	Clauses    []ParseClause
}

type ParseClause struct {
	ID      string
	Title   string
	Text    string
	Version string
}

// ParseContract 解析合同：本地 mock 生成分类与截止建议。
// 保留人工改派与已审意见，不覆盖已确认路径；仅替换条款内容并触发重算。
func (e *Engine) ParseContract(in ParseInput) (domain.Contract, error) {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()

	unlock := e.store.LockContract(in.ContractID)
	defer unlock()

	now := e.now()
	contract, err := e.store.GetContract(in.ContractID)
	if err != nil {
		contract = domain.Contract{ID: in.ContractID}
	}
	contract.Name = in.Name
	contract.ParsedAt = now

	// 记录旧条款修订号，条款再次出现时修订号递增。
	prevRevision := make(map[string]int, len(contract.Clauses))
	for _, c := range contract.Clauses {
		prevRevision[c.ID] = c.Revision
	}

	clauses := make([]domain.Clause, 0, len(in.Clauses))
	for _, raw := range in.Clauses {
		category := mock.ClassifyClause(raw.Title, raw.Text)
		revision := prevRevision[raw.ID]
		if _, existed := prevRevision[raw.ID]; existed {
			revision++
		}
		clauses = append(clauses, domain.Clause{
			ID:         raw.ID,
			ContractID: in.ContractID,
			Title:      raw.Title,
			Text:       raw.Text,
			Category:   category,
			Version:    raw.Version,
			DueDate:    mock.SuggestDueDate(now, raw.Title, raw.Text),
			Revision:   revision,
		})
	}
	contract.Clauses = clauses
	if err := e.store.UpsertContract(contract); err != nil {
		return domain.Contract{}, err
	}

	if err := e.dispatchLocked([]domain.Contract{contract}, "parse:"+in.ContractID); err != nil {
		return domain.Contract{}, err
	}
	return contract, nil
}

// DispatchContract 对单个合同执行并发安全的分派（同合同加锁）。
func (e *Engine) DispatchContract(contractID string) error {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()

	unlock := e.store.LockContract(contractID)
	defer unlock()

	contract, err := e.store.GetContract(contractID)
	if err != nil {
		return err
	}
	return e.dispatchLocked([]domain.Contract{contract}, "dispatch:"+contractID)
}

// dispatchLocked 在调用方已持有相关合同锁的前提下执行分派。
// 人工改派(manual)与已确认(confirmed)路径保持不动，
// 只重算 auto / blocked 路径。
func (e *Engine) dispatchLocked(contracts []domain.Contract, reason string) error {
	reviewers, err := e.store.LoadReviewers()
	if err != nil {
		return err
	}
	allAssignments, err := e.store.LoadAssignments()
	if err != nil {
		return err
	}

	now := e.now()
	targetIDs := make(map[string]bool, len(contracts))
	for _, c := range contracts {
		targetIDs[c.ID] = true
	}

	// 保留非目标合同的分派，以及目标合同中 manual/confirmed 的路径。
	kept := make([]domain.Assignment, 0, len(allAssignments))
	pinned := make(map[string]domain.Assignment) // clauseID -> 不可变分派
	for _, a := range allAssignments {
		if !targetIDs[a.ContractID] {
			kept = append(kept, a)
			continue
		}
		if a.Status == domain.StatusManual || a.Status == domain.StatusConfirmed {
			kept = append(kept, a)
			pinned[a.ClauseID] = a
		}
	}

	load := newLoadIndex(reviewers, kept)
	risks := make([]domain.RiskBasis, 0)
	results := append([]domain.Assignment{}, kept...)

	for _, contract := range contracts {
		contractRisks := ComputeContractRisks(contract, now)
		risks = append(risks, contractRisks...)
		riskByClause := make(map[string]domain.RiskBasis, len(contractRisks))
		for _, r := range contractRisks {
			riskByClause[r.ClauseID] = r
		}

		// 高风险条款优先分派，降低截止风险。
		ordered := append([]domain.Clause(nil), contract.Clauses...)
		slices.SortFunc(ordered, func(a, b domain.Clause) int {
			ra, rb := riskByClause[a.ID], riskByClause[b.ID]
			if c := cmp.Compare(rb.Score, ra.Score); c != 0 {
				return c
			}
			return cmp.Compare(a.ID, b.ID)
		})

		for _, clause := range ordered {
			if _, ok := pinned[clause.ID]; ok {
				continue // 人工改派 / 已确认路径不重算
			}
			results = append(results, e.assignClause(clause, reviewers, load, riskByClause[clause.ID], now))
		}
	}

	if err := e.store.SaveAssignments(results); err != nil {
		return err
	}
	if err := e.replaceRisksFor(contracts, risks); err != nil {
		return err
	}
	return e.store.AppendSnapshot(e.buildSnapshot(reviewers, load, reason))
}

// assignClause 为单条条款选择审阅人：
// 版本匹配 → 容量有空 → 风险匹配优先 → 当前负载最低 → ID 兜底。
func (e *Engine) assignClause(
	clause domain.Clause,
	reviewers []domain.Reviewer,
	load *loadIndex,
	risk domain.RiskBasis,
	now time.Time,
) domain.Assignment {
	candidates := make([]domain.Reviewer, 0)
	for _, reviewer := range reviewers {
		if !slices.Contains(reviewer.ClauseVersions, clause.Version) {
			continue
		}
		if load.spare(reviewer.ID) <= 0 {
			continue
		}
		candidates = append(candidates, reviewer)
	}

	if len(candidates) == 0 {
		return domain.Assignment{
			ClauseID:   clause.ID,
			ContractID: clause.ContractID,
			ReviewerID: "",
			Status:     domain.StatusBlocked,
			AssignedAt: now,
			UpdatedAt:  now,
			Reason:     fmt.Sprintf("无同时满足条款版本 %s 且容量有空的审阅人", clause.Version),
		}
	}

	slices.SortFunc(candidates, func(a, b domain.Reviewer) int {
		// 高风险条款优先给对该分类有专长的审阅人。
		sa, sb := specialtyBonus(a, clause.Category, risk.Level), specialtyBonus(b, clause.Category, risk.Level)
		if c := cmp.Compare(sb, sa); c != 0 {
			return c
		}
		if c := cmp.Compare(load.total(a.ID), load.total(b.ID)); c != 0 {
			return c // 负载更低者优先，平衡容量
		}
		return cmp.Compare(a.ID, b.ID)
	})

	chosen := candidates[0]
	load.add(chosen.ID)
	return domain.Assignment{
		ClauseID:   clause.ID,
		ContractID: clause.ContractID,
		ReviewerID: chosen.ID,
		Status:     domain.StatusAuto,
		AssignedAt: now,
		UpdatedAt:  now,
		Reason: fmt.Sprintf(
			"版本 %s 匹配；风险分 %d(%s)；当前负载 %d/%d",
			clause.Version, risk.Score, risk.Level, load.total(chosen.ID), chosen.Capacity,
		),
	}
}

func specialtyBonus(reviewer domain.Reviewer, category string, level domain.RiskLevel) int {
	bonus := 0
	if slices.Contains(reviewer.Specialties, category) {
		bonus += 10
	}
	if level == domain.RiskHigh {
		bonus += 5 // 高风险时专长权重进一步加大
	}
	return bonus
}

// replaceRisksFor 只替换目标合同的风险依据，其他合同的记录保留。
func (e *Engine) replaceRisksFor(contracts []domain.Contract, risks []domain.RiskBasis) error {
	targetIDs := make(map[string]bool, len(contracts))
	for _, c := range contracts {
		targetIDs[c.ID] = true
	}
	existing, err := e.store.LoadRisks()
	if err != nil {
		return err
	}
	merged := make([]domain.RiskBasis, 0, len(existing)+len(risks))
	for _, r := range existing {
		if !targetIDs[r.ContractID] {
			merged = append(merged, r)
		}
	}
	merged = append(merged, risks...)
	return e.store.SaveRisks(merged)
}

// RecalcOnCapacityChange 容量变化后只重算未确认路径：
// 锁定全部合同，manual/confirmed 保持不动。
// 调用方必须已持有 e.stateMu（公共入口为 UpdateCapacity）。
func (e *Engine) RecalcOnCapacityChange() error {
	contracts, err := e.store.LoadContracts()
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(contracts))
	for _, c := range contracts {
		ids = append(ids, c.ID)
	}
	unlock := e.store.LockAllContracts(ids)
	defer unlock()
	return e.dispatchLocked(contracts, "capacity-change")
}
