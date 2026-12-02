package engine

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"campaignboard/internal/domain"
	"campaignboard/internal/mock"
	"campaignboard/internal/store"
)

// Service 是看板的应用服务：所有写操作经同一把互斥锁串行化，
// 变更后把活动 / 锁定台账 / 补偿点全量原子写回 JSON 文件。
type Service struct {
	mu    sync.Mutex
	files *store.Files
	gw    *mock.Gateway
	now   func() time.Time

	campaigns []*domain.Campaign
	locks     []domain.LockRecord
	comps     []domain.CompensationPoint
}

// NewService 从 JSON 文件加载既有状态并创建服务。
func NewService(files *store.Files, gw *mock.Gateway) (*Service, error) {
	campaigns, err := files.LoadCampaigns()
	if err != nil {
		return nil, err
	}
	locks, err := files.LoadLocks()
	if err != nil {
		return nil, err
	}
	comps, err := files.LoadCompensations()
	if err != nil {
		return nil, err
	}
	return &Service{
		files:     files,
		gw:        gw,
		now:       time.Now,
		campaigns: campaigns,
		locks:     locks,
		comps:     comps,
	}, nil
}

// Gateway 暴露 mock 网关（故障注入控制）。
func (s *Service) Gateway() *mock.Gateway { return s.gw }

// DataDir 返回 JSON 数据目录（供健康检查 / 页面展示）。
func (s *Service) DataDir() string { return s.files.Dir }

func cloneViaJSON[T any](in T) T {
	b, err := json.Marshal(in)
	if err != nil {
		var zero T
		return zero
	}
	var out T
	_ = json.Unmarshal(b, &out)
	return out
}

// ListCampaigns 返回活动快照列表。
func (s *Service) ListCampaigns() []*domain.Campaign {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneViaJSON(s.campaigns)
}

// GetCampaign 返回单个活动快照。
func (s *Service) GetCampaign(id string) (*domain.Campaign, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.campaigns {
		if c.ID == id {
			return cloneViaJSON(c), nil
		}
	}
	return nil, fmt.Errorf("%w: 活动 %s", ErrNotFound, id)
}

// ListLocks 返回锁定台账快照。
func (s *Service) ListLocks() []domain.LockRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneViaJSON(s.locks)
}

// ListCompensations 返回补偿点快照。
func (s *Service) ListCompensations() []domain.CompensationPoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneViaJSON(s.comps)
}

// persistLocked 把三份 JSON 全量写盘；调用方必须持有 s.mu。
func (s *Service) persistLocked() error {
	if err := s.files.WriteCampaigns(s.campaigns); err != nil {
		return err
	}
	if err := s.files.WriteLocks(s.locks); err != nil {
		return err
	}
	return s.files.WriteCompensations(s.comps)
}

func (s *Service) findCampaignLocked(id string) (*domain.Campaign, error) {
	for _, c := range s.campaigns {
		if c.ID == id {
			return c, nil
		}
	}
	return nil, fmt.Errorf("%w: 活动 %s", ErrNotFound, id)
}

// CreateCampaign 正常流程入口：录入目标 / 渠道 / 日期 → 生成任务 DAG 并落盘。
func (s *Service) CreateCampaign(in domain.CampaignInput) (*domain.Campaign, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := BuildCampaign(in, s.now())
	if err != nil {
		return nil, err
	}
	s.campaigns = append(s.campaigns, c)
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneViaJSON(c), nil
}

// StartTask 把任务置为进行中。
func (s *Service) StartTask(campaignID, taskID, _ string) (*domain.Campaign, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.findCampaignLocked(campaignID)
	if err != nil {
		return nil, err
	}
	t, err := FindTask(c, taskID)
	if err != nil {
		return nil, err
	}
	if t.Status == domain.StatusDone {
		return nil, fmt.Errorf("%w: %s 已完成", ErrState, t.Title)
	}
	if t.Status == domain.StatusTodo {
		t.Status = domain.StatusDoing
	}
	t.UpdatedAt = s.now()
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneViaJSON(c), nil
}

// CompleteTask 标记任务完成；校验依赖，审批通过时自动冻结素材与审批任务。
func (s *Service) CompleteTask(campaignID, taskID, by string) (*domain.Campaign, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.findCampaignLocked(campaignID)
	if err != nil {
		return nil, err
	}
	t, err := FindTask(c, taskID)
	if err != nil {
		return nil, err
	}
	if err := s.completeLocked(c, t, by); err != nil {
		return nil, err
	}
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneViaJSON(c), nil
}

// completeLocked 完成任务的核心状态迁移与副作用（调用方持锁）。
func (s *Service) completeLocked(c *domain.Campaign, t *domain.Task, by string) error {
	if t.Status == domain.StatusDone {
		return nil
	}
	idx := TaskIndex(c)
	if blocked := IncompleteDeps(t, idx); len(blocked) > 0 {
		return fmt.Errorf("%w: %s 的前置任务未完成（%s）", ErrDependency, t.Title, joinTitles(blocked))
	}
	now := s.now()
	t.Status = domain.StatusDone
	t.CompletedAt = &now
	t.LastError = ""
	t.UpdatedAt = now

	// 审批完成 = 审批通过：冻结本审批任务及其上游素材，写入锁定台账。
	if t.Kind == domain.KindApproval {
		s.lockTaskLocked(c, t, by, "审批通过，审批结果锁定")
		for _, depID := range t.Deps {
			if dep := idx[depID]; dep != nil && dep.Kind == domain.KindCreative {
				s.lockTaskLocked(c, dep, "system", fmt.Sprintf("下游审批「%s」已通过，素材冻结不可调整顺序", t.Title))
			}
		}
	}

	allDone := true
	for _, item := range c.Tasks {
		if item.Status != domain.StatusDone {
			allDone = false
			break
		}
	}
	if allDone {
		c.Status = "completed"
	}
	c.UpdatedAt = now
	return nil
}

// MoveTask 调整任务顺序（相邻交换，带依赖与锁定校验）。
func (s *Service) MoveTask(campaignID, taskID, direction, _ string) (*domain.Campaign, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.findCampaignLocked(campaignID)
	if err != nil {
		return nil, err
	}
	if err := MoveTask(c, taskID, direction); err != nil {
		return nil, err
	}
	c.UpdatedAt = s.now()
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneViaJSON(c), nil
}

// SetTaskLock 手动锁定 / 解锁任务并追加台账。
func (s *Service) SetTaskLock(campaignID, taskID string, lock bool, by, reason string) (*domain.Campaign, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.findCampaignLocked(campaignID)
	if err != nil {
		return nil, err
	}
	t, err := FindTask(c, taskID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	if lock {
		if !t.Locked {
			if reason == "" {
				reason = "负责人确认关键任务，锁定顺序与内容"
			}
			s.lockTaskLocked(c, t, by, reason)
		}
	} else {
		if t.Locked {
			t.Locked = false
			t.LockInfo = nil
			s.locks = append(s.locks, domain.LockRecord{
				ID: mock.NewID("lk"), CampaignID: c.ID, TaskID: t.ID, TaskTitle: t.Title,
				Action: "unlock", By: by, Reason: defaultReason(reason, "手动解锁，恢复顺序调整"), At: now,
			})
		}
	}
	t.UpdatedAt = now
	c.UpdatedAt = now
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneViaJSON(c), nil
}

func (s *Service) lockTaskLocked(c *domain.Campaign, t *domain.Task, by, reason string) {
	now := s.now()
	t.Locked = true
	t.LockInfo = &domain.LockInfo{By: by, Reason: reason, At: now}
	s.locks = append(s.locks, domain.LockRecord{
		ID: mock.NewID("lk"), CampaignID: c.ID, TaskID: t.ID, TaskTitle: t.Title,
		Action: "lock", By: by, Reason: reason, At: now,
	})
}

func joinTitles(items []string) string {
	out := ""
	for i, item := range items {
		if i > 0 {
			out += "、"
		}
		out += "「" + item + "」"
	}
	return out
}

func defaultReason(reason, fallback string) string {
	if reason == "" {
		return fallback
	}
	return reason
}
