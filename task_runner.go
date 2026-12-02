package main

import (
	"fmt"
	"slices"
	"time"
)

func (a *App) runTask(taskID, key string) {
	task, ok := a.store.GetTask(taskID)
	if !ok {
		a.clearInflight(key, taskID)
		return
	}
	now := time.Now().UTC()
	task.Status = "running"
	task.Stage = "validating"
	task.Progress = 20
	task.Message = "校验字段、权限与资料版本"
	task.StartedAt = now
	task.UpdatedAt = now
	a.saveTask(task)
	a.pause()

	filter, exists := a.store.GetFilter(task.FilterID)
	if !exists {
		a.failTask(task, "筛选定义已不存在")
		a.clearInflight(key, taskID)
		return
	}
	records, state := a.store.Data()
	if filter.Estimate.SourceRevision != state.SourceRevision {
		a.failTask(task, "资料版本在预览后发生变化，请重新预览")
		a.markFilterAttention(filter.ID)
		a.clearInflight(key, taskID)
		return
	}
	issues, _ := validateTree(filter.Tree, state)
	if len(issues) > 0 {
		a.failTask(task, issues[0].Message)
		a.markFilterAttention(filter.ID)
		a.clearInflight(key, taskID)
		return
	}

	task.Stage = "scanning"
	task.Progress = 55
	task.Message = "正在扫描资料快照"
	task.UpdatedAt = time.Now().UTC()
	a.saveTask(task)
	a.pause()

	resultIDs, stats, err := evaluateTree(filter.Tree, records)
	if err != nil {
		a.failTask(task, err.Error())
		a.markFilterAttention(filter.ID)
		a.clearInflight(key, taskID)
		return
	}

	task.Stage = "snapshotting"
	task.Progress = 85
	task.Message = "保存结果与条件快照"
	task.UpdatedAt = time.Now().UTC()
	a.saveTask(task)
	a.pause()

	a.dataMu.Lock()
	latestRecords, latestState := a.store.Data()
	if !sameExecutionState(state, latestState) {
		a.dataMu.Unlock()
		a.failTask(task, "资料或权限在执行期间发生变化，请重新执行")
		a.markFilterAttention(filter.ID)
		a.clearInflight(key, taskID)
		return
	}
	snapshot, err := buildSnapshot(filter, latestRecords, latestState, resultIDs, stats)
	if err != nil {
		a.dataMu.Unlock()
		a.failTask(task, err.Error())
		a.markFilterAttention(filter.ID)
		a.clearInflight(key, taskID)
		return
	}
	if err := a.store.UpsertSnapshot(snapshot); err != nil {
		a.dataMu.Unlock()
		a.failTask(task, err.Error())
		a.markFilterAttention(filter.ID)
		a.clearInflight(key, taskID)
		return
	}

	finished := time.Now().UTC()
	filter.SnapshotID = snapshot.ID
	filter.Status = statusReady
	filter.Estimate = makeEstimate(snapshot.TotalCount, snapshot.MatchedCount, stats, snapshot.SourceRevision)
	filter.UpdatedAt = finished
	if err := a.store.UpsertFilter(filter); err != nil {
		a.dataMu.Unlock()
		a.failTask(task, err.Error())
		a.clearInflight(key, taskID)
		return
	}
	a.dataMu.Unlock()

	task.Status = "succeeded"
	task.Stage = "done"
	task.Progress = 100
	task.Message = fmt.Sprintf("扫描完成，命中 %d 份资料", snapshot.MatchedCount)
	task.MatchedCount = snapshot.MatchedCount
	task.TotalCount = snapshot.TotalCount
	task.SnapshotID = snapshot.ID
	task.FinishedAt = finished
	task.UpdatedAt = finished
	a.saveTask(task)
	a.clearInflight(key, taskID)
}

func sameExecutionState(left, right RuntimeState) bool {
	return left.SourceRevision == right.SourceRevision &&
		left.PermissionVersion == right.PermissionVersion &&
		sameVersions(left.FieldVersions, right.FieldVersions)
}

func buildSnapshot(
	filter SavedFilter,
	records []Record,
	state RuntimeState,
	resultIDs []string,
	stats []ConditionStat,
) (Snapshot, error) {
	leaves := collectConditions(filter.Tree)
	leafResults := make([]LeafSnapshot, 0, len(leaves))
	now := time.Now().UTC()
	for _, leaf := range leaves {
		matched, err := evaluateCondition(leaf, records)
		if err != nil {
			return Snapshot{}, err
		}
		leafResults = append(leafResults, LeafSnapshot{
			NodeID: leaf.ID, Field: leaf.Field, Operator: leaf.Operator, Value: leaf.Value,
			FieldVersion: state.FieldVersions[leaf.Field], MatchedIDs: sortedKeys(matched),
			Status: leafActive, ComputedAt: now,
		})
	}
	return Snapshot{
		ID: randomID("snapshot"), FilterID: filter.ID, ConditionHash: filter.ConditionHash,
		Tree: cloneTree(filter.Tree), SourceRevision: state.SourceRevision,
		FieldVersions: cloneMap(state.FieldVersions), LeafResults: leafResults,
		ResultIDs: slices.Clone(resultIDs), MatchedCount: len(resultIDs), TotalCount: len(records),
		RecalculatedNodeIDs: []string{}, Invalidations: []Invalidation{},
		CreatedAt: now, UpdatedAt: now,
	}, nil
}

func (a *App) pause() {
	if a.executionDelay > 0 {
		time.Sleep(a.executionDelay)
	}
}

func (a *App) saveTask(task ExecutionTask) {
	task.UpdatedAt = time.Now().UTC()
	_ = a.store.UpsertTask(task)
}

func (a *App) failTask(task ExecutionTask, message string) {
	task.Status = "failed"
	task.Stage = "failed"
	task.Progress = 100
	task.Message = message
	task.Error = message
	task.FinishedAt = time.Now().UTC()
	task.UpdatedAt = task.FinishedAt
	a.saveTask(task)
}

func (a *App) markFilterAttention(filterID string) {
	filter, ok := a.store.GetFilter(filterID)
	if !ok {
		return
	}
	filter.Status = statusNeedsAttention
	filter.UpdatedAt = time.Now().UTC()
	_ = a.store.UpsertFilter(filter)
}

func (a *App) clearInflight(key, taskID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.inflight[key] == taskID {
		delete(a.inflight, key)
	}
}
