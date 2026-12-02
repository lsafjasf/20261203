package main

import (
	"math/rand/v2"
	"time"
)

const (
	leaseTTL     = 4 * time.Second  // 分片租约时长
	heartbeatEvery = 1500 * time.Millisecond // 心跳续约间隔
	maxAttempts  = 3                // 分片最大尝试次数
	workerID     = "worker-1"
)

// mockFailure 返回本地 mock 的失败原因与恢复建议。
type mockFailure struct {
	Reason string
	Advice string
}

var mockFailures = []mockFailure{
	{"上下文窗口溢出：分片 token 超出模型上限", "建议调小分片大小后重试该分片"},
	{"模型限流：请求速率超过配额（mock 429）", "建议稍后自动重试，或降低并发度"},
	{"上游超时：模型推理超过 30s 未返回（mock 504）", "建议重试；若反复出现请拆分该分片"},
	{"内容审核拦截：分片包含敏感词（mock）", "建议清洗输入文本后重新提交任务"},
	{"计费校验失败：账户余额不足（mock）", "建议充值后点击“重试失败分片”"},
}

// Worker 从 Store 中租约分片并执行，心跳续约，完成后检查点落盘。
type Worker struct {
	store *Store
	stop  chan struct{}
}

func NewWorker(s *Store) *Worker {
	return &Worker{store: s, stop: make(chan struct{})}
}

func (w *Worker) Run() {
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-w.stop:
			return
		case <-tick.C:
			w.dispatch()
		}
	}
}

func (w *Worker) Stop() { close(w.stop) }

// Recover 在服务启动时调用：把崩溃遗留的租约分片回收为 pending，
// 并按 billing 留档重放已完成分片的计数（幂等，不重复计费）。
func (w *Worker) Recover() error {
	w.store.mu.Lock()
	defer w.store.mu.Unlock()
	for _, t := range w.store.tasks {
		if t.Status != StatusQueued && t.Status != StatusRunning {
			continue
		}
		t.DoneShards, t.FailedShards, t.CanceledShards = 0, 0, 0
		t.TotalTokens, t.TotalCostMilli = 0, 0
		for _, sh := range t.Shards {
			switch sh.Status {
			case ShardLeased:
				// 崩溃时持有的租约：租约随进程死亡，回收重新排队
				sh.Status = ShardPending
				sh.LeaseOwner = ""
				sh.LeaseUntil = nil
			case ShardDone:
				t.DoneShards++
				t.TotalTokens += sh.Tokens
				t.TotalCostMilli += sh.CostMilli
			case ShardFailed:
				t.FailedShards++
			case ShardCanceled:
				t.CanceledShards++
			}
		}
		if t.Status == StatusRunning || t.Status == StatusQueued {
			t.Status = StatusQueued
		}
	}
	return w.store.persistLocked()
}

// dispatch 寻找下一个可执行分片并租约执行（单 worker，串行演示）。
func (w *Worker) dispatch() {
	w.store.mu.Lock()
	now := time.Now()
	var task *Task
	var shard *Shard
	for _, t := range w.store.tasks {
		if t.Status != StatusQueued && t.Status != StatusRunning {
			continue
		}
		for _, sh := range t.Shards {
			if sh.Status == ShardPending {
				task, shard = t, sh
				break
			}
			// 租约过期（持有方崩溃）也可回收
			if sh.Status == ShardLeased && sh.LeaseUntil != nil && now.After(*sh.LeaseUntil) {
				task, shard = t, sh
				break
			}
		}
		if shard != nil {
			break
		}
	}
	if shard == nil {
		w.store.mu.Unlock()
		return
	}
	until := now.Add(leaseTTL)
	shard.Status = ShardLeased
	shard.LeaseOwner = workerID
	shard.LeaseUntil = &until
	shard.Attempts++
	task.Status = StatusRunning
	_ = w.store.persistLocked() // 检查点：租约落盘
	w.store.mu.Unlock()

	w.execute(task.ID, shard.Index)
}

// execute 模拟执行分片：心跳续约租约，结束后落盘结果与计费。
func (w *Worker) execute(taskID string, shardIndex int) {
	done := make(chan struct{})
	defer close(done)
	// 心跳 goroutine：执行期间持续续约租约
	go func() {
		t := time.NewTicker(heartbeatEvery)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				w.store.mu.Lock()
				if task, ok := w.store.tasks[taskID]; ok {
					sh := task.Shards[shardIndex]
					if sh.Status == ShardLeased && sh.LeaseOwner == workerID {
						until := time.Now().Add(leaseTTL)
						sh.LeaseUntil = &until
						_ = w.store.persistLocked()
					}
				}
				w.store.mu.Unlock()
			}
		}
	}()

	// 模拟长上下文分片推理耗时
	time.Sleep(time.Duration(800+rand.IntN(1200)) * time.Millisecond)

	w.store.mu.Lock()
	defer w.store.mu.Unlock()
	task, ok := w.store.tasks[taskID]
	if !ok {
		return
	}
	sh := task.Shards[shardIndex]
	if sh.Status != ShardLeased || sh.LeaseOwner != workerID {
		return // 租约已被回收（例如曾崩溃），放弃提交，避免重复计费
	}
	now := time.Now()
	sh.LeaseOwner = ""
	sh.LeaseUntil = nil

	if fail := w.mockShardResult(task, shardIndex); fail != nil {
		if sh.Attempts >= maxAttempts {
			sh.Status = ShardFailed
			sh.FailReason = fail.Reason
			sh.FailAdvice = fail.Advice
			sh.FinishedAt = &now
			task.FailedShards++
		} else {
			sh.Status = ShardPending // 自动重试
		}
	} else {
		sh.Status = ShardDone
		sh.Tokens = 1500 + rand.IntN(2500)
		sh.CostMilli = int64(sh.Tokens) * 2 // mock 单价：2 毫/千 token 的简化
		sh.FinishedAt = &now
		task.DoneShards++
		task.TotalTokens += sh.Tokens
		task.TotalCostMilli += sh.CostMilli
		w.store.billShardLocked(task, sh) // 幂等计费留档
	}
	w.finalizeLocked(task)
	_ = w.store.persistLocked() // 检查点：结果 + 计费落盘
}

// mockShardResult 依据任务 failRate 决定是否注入 mock 失败。
func (w *Worker) mockShardResult(t *Task, shardIndex int) *mockFailure {
	if t.FailRate > 0 && rand.IntN(100) < t.FailRate {
		f := mockFailures[(shardIndex+rand.IntN(len(mockFailures)))%len(mockFailures)]
		return &f
	}
	return nil
}

// finalizeLocked 在分片状态变化后汇总任务终态（含部分完成）。
func (w *Worker) finalizeLocked(t *Task) {
	settled := t.DoneShards + t.FailedShards + t.CanceledShards
	if settled < t.TotalShards {
		return
	}
	now := time.Now()
	t.FinishedAt = &now
	switch {
	case t.FailedShards == 0 && t.CanceledShards == 0:
		t.Status = StatusSucceeded
	case t.DoneShards == 0 && t.FailedShards > 0:
		t.Status = StatusFailed
		t.FailReason = "全部分片执行失败"
		t.FailAdvice = "请查看各分片失败原因，修复后重新提交任务"
	case t.CancelRequested:
		t.Status = StatusCanceled
	default:
		t.Status = StatusPartial
		t.FailReason = "部分分片失败"
		t.FailAdvice = "可点击“重试失败分片”仅补跑失败分片"
	}
}
