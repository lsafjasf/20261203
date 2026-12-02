package main

import (
	"net/http"
)

// cancelTask 仅停止未执行分片：pending 直接标记 canceled，
// 已租约（执行中）分片继续跑完并正常计费。
func (s *server) cancelTask(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	t, ok := s.store.tasks[r.PathValue("id")]
	if !ok {
		http.Error(w, "任务不存在", http.StatusNotFound)
		return
	}
	if t.Status != StatusQueued && t.Status != StatusRunning {
		http.Error(w, "任务已结束，无法取消", http.StatusConflict)
		return
	}
	t.CancelRequested = true
	for _, sh := range t.Shards {
		if sh.Status == ShardPending {
			sh.Status = ShardCanceled
			t.CanceledShards++
		}
	}
	s.worker.finalizeLocked(t)
	if err := s.store.persistLocked(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// retryTask 将失败分片重置为 pending，任务重新排队（恢复建议的落地动作）。
func (s *server) retryTask(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	t, ok := s.store.tasks[r.PathValue("id")]
	if !ok {
		http.Error(w, "任务不存在", http.StatusNotFound)
		return
	}
	if t.Status != StatusPartial && t.Status != StatusFailed {
		http.Error(w, "仅部分完成或失败的任务可重试", http.StatusConflict)
		return
	}
	reset := 0
	for _, sh := range t.Shards {
		if sh.Status == ShardFailed {
			sh.Status = ShardPending
			sh.Attempts = 0
			sh.FailReason = ""
			sh.FailAdvice = ""
			sh.FinishedAt = nil
			t.FailedShards--
			reset++
		}
	}
	if reset == 0 {
		http.Error(w, "没有可重试的失败分片", http.StatusConflict)
		return
	}
	t.Status = StatusQueued
	t.FinishedAt = nil
	t.FailReason = ""
	t.FailAdvice = ""
	if err := s.store.persistLocked(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, t)
}
