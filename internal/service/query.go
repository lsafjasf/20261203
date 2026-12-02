package service

import (
	"sort"

	"evalset/internal/domain"
	"evalset/internal/mock"
)

// Samples 返回全部样本（含已撤回）的拷贝视图。
func (svc *Service) Samples() []domain.Sample {
	svc.db.RLock()
	defer svc.db.RUnlock()
	out := make([]domain.Sample, len(svc.db.Samples))
	copy(out, svc.db.Samples)
	return out
}

// Batches 返回全部导入批次。
func (svc *Service) Batches() []domain.ImportBatch {
	svc.db.RLock()
	defer svc.db.RUnlock()
	out := make([]domain.ImportBatch, len(svc.db.Batches))
	copy(out, svc.db.Batches)
	return out
}

// Snapshots 按时间顺序返回版本链上的全部锁定快照。
func (svc *Service) Snapshots() []domain.Snapshot {
	svc.db.RLock()
	defer svc.db.RUnlock()
	out := make([]domain.Snapshot, len(svc.db.Snapshots))
	copy(out, svc.db.Snapshots)
	return out
}

// Snapshot 返回单个快照详情。
func (svc *Service) Snapshot(id string) (domain.Snapshot, error) {
	svc.db.RLock()
	defer svc.db.RUnlock()
	return svc.db.SnapshotByID(id)
}

// Withdrawals 返回全部撤回记录。
func (svc *Service) Withdrawals() []domain.Withdrawal {
	svc.db.RLock()
	defer svc.db.RUnlock()
	out := make([]domain.Withdrawal, len(svc.db.Withdrawals))
	copy(out, svc.db.Withdrawals)
	return out
}

// Corpus 返回训练/线上语料列表。
func (svc *Service) Corpus() []domain.CorpusEntry {
	svc.db.RLock()
	defer svc.db.RUnlock()
	out := make([]domain.CorpusEntry, len(svc.db.Corpus))
	copy(out, svc.db.Corpus)
	return out
}

// Suggestions 基于当前覆盖率短板，由本地 mock 生成新样本建议。
func (svc *Service) Suggestions(limit int) []domain.Suggestion {
	svc.db.RLock()
	defer svc.db.RUnlock()

	view := svc.coverage(svc.db.ActiveSamples())
	type candidate struct {
		tag   string
		count int
		blank bool
	}
	candidates := make([]candidate, 0, len(view.Tags))
	for _, item := range view.Tags {
		candidates = append(candidates, candidate{tag: item.Tag, count: item.Count, blank: !item.Covered})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].blank != candidates[j].blank {
			return candidates[i].blank
		}
		return candidates[i].count < candidates[j].count
	})
	if limit <= 0 || limit > len(candidates) {
		limit = len(candidates)
	}
	out := make([]domain.Suggestion, 0, limit)
	for _, candidate := range candidates[:limit] {
		reason := "标签尚未覆盖"
		if !candidate.blank {
			reason = "标签样本偏少"
		}
		out = append(out, domain.Suggestion{
			Tag:     candidate.tag,
			Content: svc.suggest.Suggest(candidate.tag, candidate.count),
			Reason:  reason,
		})
	}
	return out
}

// PrivacyScan 暴露本地 mock 隐私检测，便于在页面前置试扫。
func (svc *Service) PrivacyScan(content string) []mock.PrivacyHit {
	return svc.privacy.Scan(content)
}
