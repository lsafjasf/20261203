package engine

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"campaignboard/internal/domain"
	"campaignboard/internal/mock"
)

const dateLayout = "2006-01-02"

// BuildCampaign 根据运营输入生成活动与任务 DAG，并计算基线排期。
// 生成的任务固定覆盖：人群圈选（跨团队前置）→ 素材 → 审批 → 发送 → 检查，
// 每个渠道一条「素材-审批-发送-检查」链，依赖关系写入 Deps。
func BuildCampaign(in domain.CampaignInput, now time.Time) (*domain.Campaign, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "未命名活动 " + now.Format("01-02")
	}
	if !validGoal(in.Goal) {
		return nil, fmt.Errorf("%w: 未知活动目标 %q", ErrInvalidInput, in.Goal)
	}
	channels := mock.NormalizeChannels(in.Channels)
	if len(channels) == 0 {
		return nil, fmt.Errorf("%w: 请至少选择一个有效渠道", ErrInvalidInput)
	}
	start, err := time.Parse(dateLayout, strings.TrimSpace(in.StartDate))
	if err != nil {
		return nil, fmt.Errorf("%w: 开始日期格式应为 YYYY-MM-DD", ErrInvalidInput)
	}
	end, err := time.Parse(dateLayout, strings.TrimSpace(in.EndDate))
	if err != nil {
		return nil, fmt.Errorf("%w: 结束日期格式应为 YYYY-MM-DD", ErrInvalidInput)
	}
	if end.Before(start) {
		return nil, fmt.Errorf("%w: 结束日期不能早于开始日期", ErrInvalidInput)
	}
	owner := strings.TrimSpace(in.Owner)
	if owner == "" {
		owner = mock.OwnerOps
	}

	c := &domain.Campaign{
		ID:        mock.NewID("cmp"),
		Name:      name,
		Goal:      in.Goal,
		GoalLabel: mock.GoalLabel(in.Goal),
		Channels:  channels,
		StartDate: in.StartDate,
		EndDate:   in.EndDate,
		Owner:     owner,
		Status:    "active",
		CreatedAt: now,
		UpdatedAt: now,
	}
	c.Tasks = buildTasks(c, now)
	computeBaseline(c, start)
	RecomputeShifts(c)

	if finish, err := time.Parse(dateLayout, c.Tasks[len(c.Tasks)-1].BaseEnd); err == nil && finish.After(end) {
		c.Warnings = append(c.Warnings, fmt.Sprintf(
			"按默认工期，最后一个检查任务计划完成日为 %s，晚于活动结束日 %s，建议提前启动或压缩工期",
			c.Tasks[len(c.Tasks)-1].BaseEnd, c.EndDate))
	}
	return c, nil
}

func validGoal(goal string) bool {
	for _, g := range mock.Goals {
		if g.ID == goal {
			return true
		}
	}
	return false
}

func buildTasks(c *domain.Campaign, now time.Time) []*domain.Task {
	tasks := make([]*domain.Task, 0, 1+4*len(c.Channels))
	seq := 0
	nextSeq := func() int { seq++; return seq }

	audience := &domain.Task{
		ID: "audience", CampaignID: c.ID, Seq: nextSeq(),
		Kind: domain.KindAudience, Stage: "数据",
		Title: fmt.Sprintf("人群包圈选（%s）", c.GoalLabel),
		Team:  mock.TeamData, Owner: mock.OwnerData,
		Status: domain.StatusTodo, DurationDays: 1,
		Suggestion: &domain.Suggestion{Type: "data", Title: "人群策略建议", Segment: "按目标" + c.GoalLabel + "圈选核心人群 + 2 倍 lookalike", Extra: map[string]string{"source": "本地 mock 人群平台"}},
		CreatedAt:  now, UpdatedAt: now,
	}
	tasks = append(tasks, audience)

	for _, chID := range c.Channels {
		ch, _ := mock.ChannelByID(chID)
		creativeID := "creative-" + chID
		approvalID := "approval-" + chID
		sendID := "send-" + chID
		checkID := "check-" + chID

		tasks = append(tasks, &domain.Task{
			ID: creativeID, CampaignID: c.ID, Seq: nextSeq(),
			Kind: domain.KindCreative, Stage: "素材",
			Title:   fmt.Sprintf("素材制作 · %s", ch.Name),
			Channel: chID, ChannelName: ch.Name,
			Team: mock.TeamDesign, Owner: mock.OwnerDesign,
			Deps:   []string{audience.ID},
			Status: domain.StatusTodo, DurationDays: 2,
			Suggestion: mock.CreativeSuggestion(c.Goal, chID),
			CreatedAt:  now, UpdatedAt: now,
		})
		tasks = append(tasks, &domain.Task{
			ID: approvalID, CampaignID: c.ID, Seq: nextSeq(),
			Kind: domain.KindApproval, Stage: "审批",
			Title:   fmt.Sprintf("素材审批 · %s", ch.Name),
			Channel: chID, ChannelName: ch.Name,
			Team: mock.TeamCompliance, Owner: mock.OwnerCompliance,
			Deps:   []string{creativeID},
			Status: domain.StatusTodo, DurationDays: 1,
			Suggestion: mock.ApprovalSuggestion(c.Goal, chID),
			CreatedAt:  now, UpdatedAt: now,
		})
		tasks = append(tasks, &domain.Task{
			ID: sendID, CampaignID: c.ID, Seq: nextSeq(),
			Kind: domain.KindSend, Stage: "发送",
			Title:   fmt.Sprintf("渠道发送 · %s", ch.Name),
			Channel: chID, ChannelName: ch.Name,
			Team: mock.TeamChannel, Owner: ch.Owner,
			Deps:   []string{approvalID},
			Status: domain.StatusTodo, DurationDays: 1,
			Suggestion: mock.SendSuggestion(c.Goal, chID),
			CreatedAt:  now, UpdatedAt: now,
		})
		tasks = append(tasks, &domain.Task{
			ID: checkID, CampaignID: c.ID, Seq: nextSeq(),
			Kind: domain.KindCheck, Stage: "检查",
			Title:   fmt.Sprintf("投放检查 · %s", ch.Name),
			Channel: chID, ChannelName: ch.Name,
			Team: mock.TeamQA, Owner: mock.OwnerQA,
			Deps:   []string{sendID},
			Status: domain.StatusTodo, DurationDays: 1,
			Suggestion: &domain.Suggestion{Type: domain.KindCheck, Title: "投放检查清单", Checklist: mock.CheckChecklist(chID)},
			CreatedAt:  now, UpdatedAt: now,
		})
	}
	return tasks
}

// computeBaseline 按 DAG 最长路径计算每个任务的基线日期（含首尾）。
func computeBaseline(c *domain.Campaign, campaignStart time.Time) {
	byID := TaskIndex(c)
	for _, t := range TasksBySeq(c) {
		earliest := campaignStart
		for _, depID := range t.Deps {
			dep := byID[depID]
			depEnd, err := time.Parse(dateLayout, dep.BaseEnd)
			if err != nil {
				continue
			}
			// 依赖任务结束的次日才能开始本任务。
			candidate := depEnd.AddDate(0, 0, 1)
			if candidate.After(earliest) {
				earliest = candidate
			}
		}
		t.BaseStart = earliest.Format(dateLayout)
		t.BaseEnd = earliest.AddDate(0, 0, t.DurationDays-1).Format(dateLayout)
	}
}

// TaskIndex 建立任务 ID 索引。
func TaskIndex(c *domain.Campaign) map[string]*domain.Task {
	idx := make(map[string]*domain.Task, len(c.Tasks))
	for _, t := range c.Tasks {
		idx[t.ID] = t
	}
	return idx
}

// TasksBySeq 按全局顺序返回任务。
func TasksBySeq(c *domain.Campaign) []*domain.Task {
	out := make([]*domain.Task, len(c.Tasks))
	copy(out, c.Tasks)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

// FindTask 在活动中查找任务。
func FindTask(c *domain.Campaign, taskID string) (*domain.Task, error) {
	for _, t := range c.Tasks {
		if t.ID == taskID {
			return t, nil
		}
	}
	return nil, fmt.Errorf("%w: 任务 %s", ErrNotFound, taskID)
}

// IncompleteDeps 返回尚未完成的依赖任务标题。
func IncompleteDeps(t *domain.Task, idx map[string]*domain.Task) []string {
	var blocked []string
	for _, depID := range t.Deps {
		if dep := idx[depID]; dep != nil && dep.Status != domain.StatusDone {
			blocked = append(blocked, dep.Title)
		}
	}
	return blocked
}
