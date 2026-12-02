// Package service 编排导入检测、版本链、撤回、覆盖率与本地建议。
package service

import (
	"crypto/rand"
	"encoding/hex"
	"math"
	"sort"
	"sync"
	"time"

	"evalset/internal/domain"
	"evalset/internal/mock"
	"evalset/internal/store"
)

// Service 是应用门面，写操作通过 mu 串行化，保证快照与版本链一致。
type Service struct {
	mu      sync.Mutex
	db      *store.DB
	privacy *mock.PrivacyScanner
	suggest *mock.Suggester
}

// New 组装服务依赖。
func New(db *store.DB) *Service {
	return &Service{
		db:      db,
		privacy: mock.NewPrivacyScanner(),
		suggest: mock.NewSuggester(),
	}
}

func newID(prefix string) string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand 失败在正常环境不可恢复，时间戳兜底仅为编译完整性。
		return prefix + time.Now().Format("150405.000000")
	}
	return prefix + "_" + hex.EncodeToString(buf)
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

func round2(value float64) float64 { return math.Round(value*100) / 100 }

// tagCounts 统计给定样本集合中每个标签的样本数。
func tagCounts(samples []domain.Sample) map[string]int {
	counts := make(map[string]int)
	for _, sample := range samples {
		for _, tag := range sample.Tags {
			counts[tag]++
		}
	}
	return counts
}

// coverage 基于标签全集计算覆盖率视图，未知标签附加在末尾以便发现盲区。
func (svc *Service) coverage(samples []domain.Sample) domain.CoverageView {
	counts := tagCounts(samples)
	view := domain.CoverageView{
		TagCounts:     counts,
		TotalTagCount: len(svc.db.Tags),
		ActiveSamples: len(samples),
	}
	seen := make(map[string]bool, len(counts))
	for _, tag := range svc.db.Tags {
		count := counts[tag]
		view.Tags = append(view.Tags, domain.TagCoverage{
			Tag:     tag,
			Count:   count,
			Covered: count > 0,
		})
		if count > 0 {
			view.CoveredTagCount++
		}
		seen[tag] = true
	}
	extras := make([]string, 0)
	for tag := range counts {
		if !seen[tag] {
			extras = append(extras, tag)
		}
	}
	sort.Strings(extras)
	for _, tag := range extras {
		view.Tags = append(view.Tags, domain.TagCoverage{Tag: tag, Count: counts[tag], Covered: true})
	}
	if view.TotalTagCount > 0 {
		view.CoveragePercent = round2(float64(view.CoveredTagCount) / float64(view.TotalTagCount) * 100)
	}
	return view
}

// Coverage 返回当前有效样本的覆盖率视图。
func (svc *Service) Coverage() domain.CoverageView {
	svc.db.RLock()
	defer svc.db.RUnlock()
	return svc.coverage(svc.db.ActiveSamples())
}

// lockSnapshot 以当前有效样本固化一个不可变快照，并接到版本链尾部。
func (svc *Service) lockSnapshot(reason, refID string, prevPercent float64) (domain.Snapshot, error) {
	active := svc.db.ActiveSamples()
	view := svc.coverage(active)
	parentID := ""
	if latest, ok := svc.db.LatestSnapshot(); ok {
		parentID = latest.ID
	}
	ids := make([]string, 0, len(active))
	for _, sample := range active {
		ids = append(ids, sample.ID)
	}
	snapshot := domain.Snapshot{
		ID:              newID("snap"),
		ParentID:        parentID,
		Reason:          reason,
		RefID:           refID,
		CreatedAt:       nowUTC(),
		Locked:          true,
		SampleIDs:       ids,
		TagCounts:       view.TagCounts,
		CoveredTagCount: view.CoveredTagCount,
		TotalTagCount:   view.TotalTagCount,
		CoveragePercent: view.CoveragePercent,
		PrevPercent:     prevPercent,
	}
	svc.db.Snapshots = append(svc.db.Snapshots, snapshot)
	if err := svc.db.Save(); err != nil {
		return domain.Snapshot{}, err
	}
	return snapshot, nil
}
