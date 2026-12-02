package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"
)

var (
	ErrChainNotFound = errors.New("调用链不存在")
	ErrChainTerminal = errors.New("调用链已是终态，无法操作")
)

// Engine 由 Go 标准库编排幂等键与四态结果。
type Engine struct {
	store     *Store
	tool      MockTool
	judge     MockRetryJudge
	reconcile *MockReconciler
}

func NewEngine(store *Store) *Engine {
	return &Engine{
		store:     store,
		tool:      MockTool{},
		judge:     MockRetryJudge{MaxAttempts: 3},
		reconcile: NewMockReconciler(),
	}
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Submit 携带幂等键发起一次工具调用编排。
// 幂等键已存在时直接返回既有调用链，不重复执行。
func (e *Engine) Submit(tool, payload, idemKey, mockOutcome string) (*Chain, bool, error) {
	if idemKey == "" {
		idemKey = "idem-" + newID()
	}
	if existing, ok := e.store.FindByIdempotencyKey(idemKey); ok {
		return existing, false, nil
	}
	now := time.Now()
	chain := &Chain{
		ID:             newID(),
		IdempotencyKey: idemKey,
		Tool:           tool,
		Payload:        payload,
		MockOutcome:    mockOutcome,
		Status:         StatusNotExecuted,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := e.store.PutChain(chain); err != nil {
		return nil, false, err
	}
	e.run(chain)
	return chain, true, nil
}

// run 同步编排：失败可重试时经重试判断器退避重试；
// 结果未知时禁止直接重发，先对账，未命中则挂起等待人工或再次对账。
func (e *Engine) run(chain *Chain) {
	for {
		attempt := len(chain.Attempts) + 1
		res := e.tool.Execute(chain.Tool, chain.Payload, chain.MockOutcome, attempt)
		now := time.Now()
		chain.Attempts = append(chain.Attempts, Attempt{
			Seq: attempt, StartedAt: now, FinishedAt: now,
			Outcome: res.Outcome, Detail: res.Detail,
		})
		switch res.Outcome {
		case StatusSuccess:
			chain.Status = StatusSuccess
			chain.UpdatedAt = time.Now()
			_ = e.store.PutChain(chain)
			return
		case StatusFailedRetryable:
			retry, backoffMs, note := e.judge.Advise(attempt)
			chain.Attempts[len(chain.Attempts)-1].Detail += "；" + note
			if !retry {
				chain.Status = StatusFailedRetryable
				chain.UpdatedAt = time.Now()
				_ = e.store.PutChain(chain)
				return
			}
			chain.UpdatedAt = time.Now()
			_ = e.store.PutChain(chain)
			time.Sleep(time.Duration(backoffMs) * time.Millisecond)
		default: // StatusUnknown
			e.enterUnknown(chain)
			return
		}
	}
}

// enterUnknown 记录未知结果并立即对账一次；未命中则保持挂起。
func (e *Engine) enterUnknown(chain *Chain) {
	chain.Status = StatusUnknown
	chain.UpdatedAt = time.Now()
	_ = e.store.PutChain(chain)
	_ = e.store.AddUnknown(UnknownRecord{
		ChainID:        chain.ID,
		IdempotencyKey: chain.IdempotencyKey,
		Tool:           chain.Tool,
		CreatedAt:      time.Now(),
	})
	e.Reconcile(chain.ID) // 结果未知时先查询外部记录，不能直接再次执行
}

// Reconcile 查询外部对账记录，决定未知调用链的后续走向。
func (e *Engine) Reconcile(chainID string) (*Chain, error) {
	chain, ok := e.store.GetChain(chainID)
	if !ok {
		return nil, ErrChainNotFound
	}
	if chain.Status != StatusUnknown {
		return chain, nil
	}
	rec := e.reconcile.Query(chain.IdempotencyKey, chain.MockOutcome)
	switch {
	case rec.Found && rec.Outcome == StatusSuccess:
		chain.Status = StatusSuccess
		chain.Attempts = append(chain.Attempts, Attempt{
			Seq: len(chain.Attempts) + 1, StartedAt: time.Now(), FinishedAt: time.Now(),
			Outcome: StatusSuccess, Detail: "对账确认：" + rec.Note,
		})
		_ = e.store.MarkReconciled(chain.ID, rec.Note)
	case rec.Found && rec.Outcome == StatusNotExecuted:
		// 外部确认未执行，允许安全重发一次
		_ = e.store.MarkReconciled(chain.ID, rec.Note)
		chain.Status = StatusNotExecuted
		chain.UpdatedAt = time.Now()
		_ = e.store.PutChain(chain)
		chain.MockOutcome = "success" // 重发由 mock 保证成功，模拟外部已可重试
		e.run(chain)
		return chain, nil
	default:
		chain.Attempts = append(chain.Attempts, Attempt{
			Seq: len(chain.Attempts) + 1, StartedAt: time.Now(), FinishedAt: time.Now(),
			Outcome: StatusUnknown, Detail: "对账：" + rec.Note,
		})
	}
	chain.UpdatedAt = time.Now()
	_ = e.store.PutChain(chain)
	return chain, nil
}

// End 手工结束挂起（结果未知）任务，并写入补偿记录。
func (e *Engine) End(chainID, reason string) (*Chain, error) {
	chain, ok := e.store.GetChain(chainID)
	if !ok {
		return nil, ErrChainNotFound
	}
	if chain.Status != StatusUnknown {
		return nil, ErrChainTerminal
	}
	if reason == "" {
		reason = "人工确认挂起任务不再推进"
	}
	chain.Status = StatusEnded
	chain.UpdatedAt = time.Now()
	chain.Attempts = append(chain.Attempts, Attempt{
		Seq: len(chain.Attempts) + 1, StartedAt: time.Now(), FinishedAt: time.Now(),
		Outcome: StatusEnded, Detail: "手工结束：" + reason,
	})
	if err := e.store.PutChain(chain); err != nil {
		return nil, err
	}
	_ = e.store.MarkReconciled(chain.ID, "手工结束")
	err := e.store.AddCompensation(Compensation{
		ChainID:        chain.ID,
		IdempotencyKey: chain.IdempotencyKey,
		Reason:         reason,
		CreatedAt:      time.Now(),
	})
	return chain, err
}
