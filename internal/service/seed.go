package service

import "evalset/internal/domain"

// SeedIfEmpty 在空库时写入标签全集、训练/线上语料和初始样本，
// 并锁定第一个评测快照，保证页面开箱即有数据。
func (svc *Service) SeedIfEmpty() error {
	svc.mu.Lock()
	defer svc.mu.Unlock()

	if len(svc.db.Samples) > 0 || len(svc.db.Snapshots) > 0 {
		return nil
	}

	svc.db.Tags = []string{"意图识别", "实体抽取", "多轮对话", "安全合规", "摘要生成", "数学推理"}
	svc.db.Corpus = []domain.CorpusEntry{
		{ID: "train_001", Source: "training", Content: "如何重置我的登录密码"},
		{ID: "train_002", Source: "training", Content: "把订单状态改成已发货"},
		{ID: "online_001", Source: "online", Content: "今天上海天气怎么样"},
	}

	seedSamples := []struct {
		content string
		tags    []string
	}{
		{"帮我从这段话里提取公司名称和签约日期", []string{"实体抽取"}},
		{"总结一下这份会议纪要的三个关键结论", []string{"摘要生成"}},
		{"用户先问退款又改问发票，应该怎么承接上下文", []string{"多轮对话", "意图识别"}},
	}
	batchID := newID("batch")
	for _, seed := range seedSamples {
		svc.db.Samples = append(svc.db.Samples, domain.Sample{
			ID:            newID("smp"),
			Content:       domain.NormalizeContent(seed.content),
			Tags:          seed.tags,
			DedupKey:      domain.DedupKey(seed.content),
			SourceBatchID: batchID,
			SourceName:    "seed",
			SourceVersion: "v0",
			CreatedAt:     nowUTC(),
			Status:        "active",
		})
	}
	svc.db.Batches = append(svc.db.Batches, domain.ImportBatch{
		ID:          batchID,
		Source:      "seed",
		Version:     "v0",
		ImportedAt:  nowUTC(),
		ImportedIDs: sampleIDs(svc.db.Samples),
	})

	view := svc.coverage(svc.db.ActiveSamples())
	svc.db.Batches[0].CoverageBefore = 0
	svc.db.Batches[0].CoverageAfter = view.CoveragePercent

	if _, err := svc.lockSnapshot("seed", batchID, 0); err != nil {
		return err
	}
	svc.db.Batches[0].SnapshotID = svc.db.Snapshots[0].ID
	return svc.db.Save()
}

func sampleIDs(samples []domain.Sample) []string {
	ids := make([]string, 0, len(samples))
	for _, sample := range samples {
		ids = append(ids, sample.ID)
	}
	return ids
}
