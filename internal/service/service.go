// Package service 实现受任务目标、权限、资源版本与项目状态约束的资料推荐，
// 并保证权限撤销/项目切换即时撤下、新增资料只重算受影响项、固定项不被自动移除。
package service

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"readinglist/internal/domain"
	"readinglist/internal/mock"
	"readinglist/internal/store"
)

// Service 持有 JSON 存储并串行化所有写操作。
type Service struct {
	db *store.DB
	mu sync.Mutex
}

func New(db *store.DB) *Service {
	return &Service{db: db}
}

func nowUTC() time.Time {
	return time.Now().UTC()
}

func newID(prefix string) string {
	raw := make([]byte, 6)
	_, _ = rand.Read(raw)
	return prefix + "-" + hex.EncodeToString(raw)
}

// SeedIfEmpty 在空库时写入本地 mock 候选、两个演示项目与初始推荐，
// 保证阅读清单页开箱即有数据。
func (svc *Service) SeedIfEmpty() error {
	svc.mu.Lock()
	defer svc.mu.Unlock()

	state := svc.db.Snapshot()
	if len(state.Projects) > 0 || len(state.Resources) > 0 {
		return nil
	}

	seeded := mock.Candidates()
	projects := []domain.Project{
		{
			ID: "prj-alpha", Name: "Alpha 客户交付项目",
			Status:         domain.ProjectActive,
			Goals:          []string{"目标拆解", "进度跟踪", "风险同步"},
			ContextVersion: "4.0.0",
			Roles: map[string][]string{
				"member":  {"doc.read", "plan.read", "template.use", "contact.view"},
				"auditor": {"security.read", "doc.read"},
			},
		},
		{
			ID: "prj-beta", Name: "Beta 内部效率项目",
			Status:         domain.ProjectPaused,
			Goals:          []string{"权限治理"},
			ContextVersion: "2.3.0",
			Roles: map[string][]string{
				"member": {"doc.read", "contact.view"},
			},
		},
	}

	err := svc.db.Mutate(func(st *domain.State) error {
		st.Resources = seeded
		st.Projects = projects
		st.GeneratedAt = nowUTC()
		for _, project := range projects {
			if err := svc.recomputeLocked(st, recomputeRequest{
				ProjectID: project.ID,
				Trigger:   "seed",
				Scope:     "project",
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return svc.db.Save()
}
