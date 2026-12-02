package engine

import (
	"fmt"
	"time"

	"campaignboard/internal/domain"
	"campaignboard/internal/mock"
)

// RecomputeShifts 依据每个任务的直接延期 OwnDelayDays 与 DAG 依赖，
// 按拓扑顺序计算总偏移 ShiftDays，并把计划日期整体平移。
//
//	shift(t) = ownDelay(t) + max(shift(dep) for dep in deps(t))
//
// 返回每个任务相对调用前的偏移增量（用于生成传播记录）。
func RecomputeShifts(c *domain.Campaign) map[string]int {
	idx := TaskIndex(c)
	oldShift := make(map[string]int, len(c.Tasks))
	for _, t := range c.Tasks {
		oldShift[t.ID] = t.ShiftDays
	}
	for _, t := range TasksBySeq(c) {
		upstream := 0
		for _, depID := range t.Deps {
			if dep := idx[depID]; dep != nil && dep.ShiftDays > upstream {
				upstream = dep.ShiftDays
			}
		}
		t.ShiftDays = t.OwnDelayDays + upstream
		shiftDates(t)
	}
	delta := make(map[string]int, len(c.Tasks))
	for _, t := range c.Tasks {
		delta[t.ID] = t.ShiftDays - oldShift[t.ID]
	}
	return delta
}

func shiftDates(t *domain.Task) {
	baseStart, err := time.Parse(dateLayout, t.BaseStart)
	if err != nil {
		return
	}
	baseEnd, err := time.Parse(dateLayout, t.BaseEnd)
	if err != nil {
		return
	}
	t.PlannedStart = baseStart.AddDate(0, 0, t.ShiftDays).Format(dateLayout)
	t.PlannedEnd = baseEnd.AddDate(0, 0, t.ShiftDays).Format(dateLayout)
}

// BuildDelayEventWithDelta 使用 RecomputeShifts 返回的增量构造事件。
func BuildDelayEventWithDelta(c *domain.Campaign, source *domain.Task, days int, sourceKind, reason string, delta map[string]int) domain.DelayEvent {
	idx := TaskIndex(c)
	dependents := map[string][]*domain.Task{}
	for _, t := range c.Tasks {
		for _, depID := range t.Deps {
			dependents[depID] = append(dependents[depID], t)
		}
	}
	pathCross := map[string]bool{source.ID: false}
	queue := []string{source.ID}
	visited := map[string]bool{source.ID: true}
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		for _, v := range dependents[u] {
			edgeCross := idx[u].Team != v.Team
			pathCross[v.ID] = pathCross[u] || edgeCross
			if !visited[v.ID] {
				visited[v.ID] = true
				queue = append(queue, v.ID)
			}
		}
	}

	ev := domain.DelayEvent{
		ID:         mock.NewID("de"),
		CampaignID: c.ID,
		TaskID:     source.ID,
		TaskTitle:  source.Title,
		Team:       source.Team,
		Source:     sourceKind,
		Days:       days,
		Reason:     reason,
		CreatedAt:  time.Now(),
	}
	for _, t := range TasksBySeq(c) {
		added := delta[t.ID]
		if t.ID == source.ID || added <= 0 {
			continue
		}
		viaTitle := ""
		bestShift := -1
		for _, depID := range t.Deps {
			dep := idx[depID]
			if dep != nil && dep.ShiftDays > bestShift {
				bestShift = dep.ShiftDays
				viaTitle = dep.Title
			}
		}
		cross := pathCross[t.ID] || t.Team != source.Team
		ev.Propagated = append(ev.Propagated, domain.Propagation{
			TaskID: t.ID, Title: t.Title, Team: t.Team,
			Days: added, CrossTeam: cross, Via: viaTitle,
		})
		if cross {
			ev.CrossTeam = true
		}
	}
	return ev
}

// MoveTask 让任务与相邻任务交换顺序。
// 约束：被移动任务与相邻任务都不能锁定；交换后必须仍满足所有依赖边的先后关系。
func MoveTask(c *domain.Campaign, taskID, direction string) error {
	t, err := FindTask(c, taskID)
	if err != nil {
		return err
	}
	if t.Locked {
		return fmt.Errorf("%w: %s 已锁定", ErrLocked, t.Title)
	}
	ordered := TasksBySeq(c)
	pos := -1
	for i, item := range ordered {
		if item.ID == taskID {
			pos = i
			break
		}
	}
	neighborPos := pos - 1
	if direction == "down" {
		neighborPos = pos + 1
	} else if direction != "up" {
		return fmt.Errorf("%w: direction 必须是 up 或 down", ErrInvalidInput)
	}
	if neighborPos < 0 || neighborPos >= len(ordered) {
		return fmt.Errorf("%w: 已经到达顺序边界", ErrInvalidInput)
	}
	neighbor := ordered[neighborPos]
	if neighbor.Locked {
		return fmt.Errorf("%w: 相邻任务 %s 已锁定", ErrLocked, neighbor.Title)
	}
	t.Seq, neighbor.Seq = neighbor.Seq, t.Seq
	if !orderRespectsDeps(c) {
		t.Seq, neighbor.Seq = neighbor.Seq, t.Seq
		return fmt.Errorf("%w: %s 不能越过其依赖或下游任务", ErrOrderViolation, t.Title)
	}
	now := time.Now()
	t.UpdatedAt = now
	neighbor.UpdatedAt = now
	return nil
}

func orderRespectsDeps(c *domain.Campaign) bool {
	seq := make(map[string]int, len(c.Tasks))
	for _, t := range c.Tasks {
		seq[t.ID] = t.Seq
	}
	for _, t := range c.Tasks {
		for _, depID := range t.Deps {
			if seq[depID] >= seq[t.ID] {
				return false
			}
		}
	}
	return true
}
