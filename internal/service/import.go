package service

import (
	"fmt"
	"strings"

	"evalset/internal/domain"
)

// ImportRequest 是导入接口的请求体，来源与版本必填。
type ImportRequest struct {
	Source  string              `json:"source"`
	Version string              `json:"version"`
	Items   []domain.ImportItem `json:"items"`
}

// ImportResult 返回本次导入的拦截明细、采纳样本与锁定快照。
type ImportResult struct {
	Batch    domain.ImportBatch `json:"batch"`
	Samples  []domain.Sample    `json:"samples"`
	Snapshot *domain.Snapshot   `json:"snapshot,omitempty"`
}

// Import 依次执行空内容、隐私、训练污染、去重检测，仅让通过者进入评测集，
// 然后计算覆盖率变化并锁定本次评测快照。
func (svc *Service) Import(req ImportRequest) (ImportResult, error) {
	svc.mu.Lock()
	defer svc.mu.Unlock()

	if strings.TrimSpace(req.Source) == "" || strings.TrimSpace(req.Version) == "" {
		return ImportResult{}, fmt.Errorf("source 和 version 不能为空")
	}
	if len(req.Items) == 0 {
		return ImportResult{}, fmt.Errorf("items 不能为空")
	}

	before := svc.coverage(svc.db.ActiveSamples())
	batch := domain.ImportBatch{
		ID:             newID("batch"),
		Source:         strings.TrimSpace(req.Source),
		Version:        strings.TrimSpace(req.Version),
		ImportedAt:     nowUTC(),
		CoverageBefore: before.CoveragePercent,
	}

	corpus := make(map[string]domain.CorpusEntry, len(svc.db.Corpus))
	for _, entry := range svc.db.Corpus {
		corpus[domain.DedupKey(entry.Content)] = entry
	}

	seen := make(map[string]bool)
	accepted := make([]domain.Sample, 0, len(req.Items))
	for _, item := range req.Items {
		normalized := domain.NormalizeContent(item.Content)
		if normalized == "" {
			batch.Rejected = append(batch.Rejected, domain.RejectedItem{
				Content: item.Content, Reason: "invalid", Detail: "内容为空",
			})
			continue
		}

		if hits := svc.privacy.Scan(item.Content); len(hits) > 0 {
			labels := make([]string, 0, len(hits))
			for _, hit := range hits {
				labels = append(labels, hit.Label)
			}
			batch.Rejected = append(batch.Rejected, domain.RejectedItem{
				Content: item.Content, Reason: "privacy",
				Detail: "命中隐私规则: " + strings.Join(labels, ", "),
			})
			continue
		}

		key := domain.DedupKey(item.Content)
		if entry, ok := corpus[key]; ok {
			batch.Rejected = append(batch.Rejected, domain.RejectedItem{
				Content: item.Content, Reason: "polluted",
				Detail: fmt.Sprintf("与%s语料 %s 内容一致", entry.Source, entry.ID),
			})
			continue
		}

		if existing, ok := svc.db.FindSample(key); ok {
			batch.Rejected = append(batch.Rejected, domain.RejectedItem{
				Content: item.Content, Reason: "duplicate",
				Detail: "与样本 " + existing.ID + " 去重键一致",
			})
			continue
		}
		if seen[key] {
			batch.Rejected = append(batch.Rejected, domain.RejectedItem{
				Content: item.Content, Reason: "duplicate", Detail: "与本批次内其他样本重复",
			})
			continue
		}

		tags := normalizeTags(item.Tags)
		sample := domain.Sample{
			ID:            newID("smp"),
			Content:       normalized,
			Tags:          tags,
			DedupKey:      key,
			SourceBatchID: batch.ID,
			SourceName:    batch.Source,
			SourceVersion: batch.Version,
			CreatedAt:     nowUTC(),
			Status:        "active",
		}
		svc.db.Samples = append(svc.db.Samples, sample)
		accepted = append(accepted, sample)
		batch.ImportedIDs = append(batch.ImportedIDs, sample.ID)
		seen[key] = true
	}

	after := svc.coverage(svc.db.ActiveSamples())
	batch.CoverageAfter = after.CoveragePercent

	result := ImportResult{Batch: batch, Samples: accepted}
	if len(accepted) > 0 {
		snapshot, err := svc.lockSnapshot("import", batch.ID, before.CoveragePercent)
		if err != nil {
			return ImportResult{}, err
		}
		batch.SnapshotID = snapshot.ID
		result.Snapshot = &snapshot
	}

	svc.db.Batches = append(svc.db.Batches, batch)
	if err := svc.db.Save(); err != nil {
		return ImportResult{}, err
	}
	result.Batch = batch
	return result, nil
}

func normalizeTags(tags []string) []string {
	unique := make(map[string]bool, len(tags))
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || unique[tag] {
			continue
		}
		unique[tag] = true
		out = append(out, tag)
	}
	return out
}
