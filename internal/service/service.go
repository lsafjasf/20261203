package service

import (
	"errors"
	"fmt"
	"sync"

	"github.com/lsafjasf/auditserver/internal/domain"
	"github.com/lsafjasf/auditserver/internal/insight"
	"github.com/lsafjasf/auditserver/internal/merge"
	"github.com/lsafjasf/auditserver/internal/seed"
	"github.com/lsafjasf/auditserver/internal/store"
)

var (
	ErrNotFound        = errors.New("申请不存在")
	ErrVersionConflict = errors.New("版本冲突：该申请已被其他审核人员修改")
	ErrFieldNotFound   = errors.New("字段不存在")
	ErrFieldConfirmed  = errors.New("字段已确认，补充材料不能覆盖")
)

// Service 在内存状态之上执行业务规则，每次变更后持久化到 JSON。
type Service struct {
	mu    sync.Mutex
	store *store.Store
	state domain.State
}

func New(st *store.Store, useSeed bool) (*Service, error) {
	s := &Service{store: st}
	state, err := st.Load()
	if err != nil {
		return nil, err
	}
	if len(state.Submissions) == 0 && useSeed {
		state = seed.Build()
		if err := st.Save(state); err != nil {
			return nil, err
		}
	}
	s.state = state
	return s, nil
}

// Snapshot 返回完整状态的深拷贝。
func (s *Service) Snapshot() domain.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return deepCopy(s.state)
}

// ListApplications 返回归并后的申请列表；conflictOnly 时仅返回含冲突字段的申请。
func (s *Service) ListApplications(conflictOnly bool) []domain.MergedApplication {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.MergedApplication, 0, len(s.state.Applications))
	for _, app := range s.state.Applications {
		if conflictOnly && !merge.HasConflict(app) {
			continue
		}
		out = append(out, deepCopyApp(app))
	}
	return out
}

// GetApplication 返回单个申请。
func (s *Service) GetApplication(appID string) (domain.MergedApplication, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	app, ok := s.findApp(appID)
	if !ok {
		return domain.MergedApplication{}, ErrNotFound
	}
	return deepCopyApp(app), nil
}

// ListMaterials 返回全部材料（含撤回标记）。
func (s *Service) ListMaterials() []domain.Material {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]string, 0, len(s.state.Materials))
	for id := range s.state.Materials {
		ids = append(ids, id)
	}
	out := make([]domain.Material, 0, len(ids))
	for _, id := range ids {
		out = append(out, s.state.Materials[id])
	}
	return out
}

// Insights 返回某申请的本地 mock 洞察结果。
func (s *Service) Insights(appID string) ([]domain.Insight, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	app, ok := s.findApp(appID)
	if !ok {
		return nil, ErrNotFound
	}
	return insight.Derive(app, s.state.Materials), nil
}

func (s *Service) findApp(appID string) (domain.MergedApplication, bool) {
	for _, app := range s.state.Applications {
		if app.ApplicationID == appID {
			return app, true
		}
	}
	return domain.MergedApplication{}, false
}

func (s *Service) findAppIndex(appID string) int {
	for i := range s.state.Applications {
		if s.state.Applications[i].ApplicationID == appID {
			return i
		}
	}
	return -1
}

// checkVersion 校验乐观并发版本，不一致时返回带服务端快照的冲突错误。
func checkVersion(app *domain.MergedApplication, expected int) error {
	if expected != 0 && expected != app.Version {
		return fmt.Errorf("%w（当前版本 v%d，提交基于 v%d）",
			ErrVersionConflict, app.Version, expected)
	}
	return nil
}

// persist 必须在持有 s.mu 时调用。
func (s *Service) persist() error {
	return s.store.Save(s.state)
}
