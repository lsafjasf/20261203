package service

import (
	"fmt"
	"strings"

	"evalset/internal/domain"
)

// Withdraw 标记样本撤回，仅为历史上包含该样本的相关快照派生新版本，
// 未包含该样本的快照保持锁定且完全不动。
func (svc *Service) Withdraw(sampleID, reason string) (domain.Withdrawal, error) {
	svc.mu.Lock()
	defer svc.mu.Unlock()

	if strings.TrimSpace(reason) == "" {
		return domain.Withdrawal{}, fmt.Errorf("撤回原因不能为空")
	}

	target, err := svc.db.SampleByID(sampleID)
	if err != nil {
		return domain.Withdrawal{}, err
	}
	if target.Status == "withdrawn" {
		return domain.Withdrawal{}, fmt.Errorf("样本 %s 已撤回", sampleID)
	}

	before := svc.coverage(svc.db.ActiveSamples())

	target.Status = "withdrawn"
	target.WithdrawReason = strings.TrimSpace(reason)
	target.WithdrawnAt = nowUTC()
	for i := range svc.db.Samples {
		if svc.db.Samples[i].ID == sampleID {
			svc.db.Samples[i] = target
			break
		}
	}

	affected := make([]string, 0)
	for _, snapshot := range svc.db.Snapshots {
		if containsString(snapshot.SampleIDs, sampleID) {
			affected = append(affected, snapshot.ID)
		}
	}

	newSnapshot, err := svc.lockSnapshot("withdraw", sampleID, before.CoveragePercent)
	if err != nil {
		return domain.Withdrawal{}, err
	}

	record := domain.Withdrawal{
		ID:                  newID("wdr"),
		SampleID:            sampleID,
		Reason:              target.WithdrawReason,
		CreatedAt:           nowUTC(),
		AffectedSnapshotIDs: affected,
		NewSnapshotID:       newSnapshot.ID,
	}
	svc.db.Withdrawals = append(svc.db.Withdrawals, record)
	if err := svc.db.Save(); err != nil {
		return domain.Withdrawal{}, err
	}
	return record, nil
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
