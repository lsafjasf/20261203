package assign

import (
	"sort"

	"contractdispatch/internal/domain"
)

// loadIndex 在一次分派过程中实时跟踪各审阅人的负载。
type loadIndex struct {
	capacity map[string]int
	counts   map[string]int
}

func newLoadIndex(reviewers []domain.Reviewer, existing []domain.Assignment) *loadIndex {
	idx := &loadIndex{
		capacity: make(map[string]int, len(reviewers)),
		counts:   make(map[string]int, len(reviewers)),
	}
	for _, reviewer := range reviewers {
		idx.capacity[reviewer.ID] = reviewer.Capacity
		idx.counts[reviewer.ID] = 0
	}
	for _, assignment := range existing {
		if assignment.ReviewerID == "" {
			continue
		}
		if _, ok := idx.capacity[assignment.ReviewerID]; ok {
			idx.counts[assignment.ReviewerID]++
		}
	}
	return idx
}

func (l *loadIndex) add(reviewerID string) {
	l.counts[reviewerID]++
}

func (l *loadIndex) total(reviewerID string) int {
	return l.counts[reviewerID]
}

func (l *loadIndex) spare(reviewerID string) int {
	return l.capacity[reviewerID] - l.counts[reviewerID]
}

// buildSnapshot 生成带分状态计数的负载快照。
func (e *Engine) buildSnapshot(reviewers []domain.Reviewer, load *loadIndex, reason string) domain.LoadSnapshot {
	assignments, err := e.store.LoadAssignments()
	if err != nil {
		assignments = nil
	}

	byReviewer := make(map[string]*domain.ReviewerLoad, len(reviewers))
	loads := make([]domain.ReviewerLoad, 0, len(reviewers))
	for _, reviewer := range reviewers {
		byReviewer[reviewer.ID] = &domain.ReviewerLoad{
			ReviewerID: reviewer.ID,
			Name:       reviewer.Name,
			Capacity:   reviewer.Capacity,
		}
	}
	for _, assignment := range assignments {
		entry := byReviewer[assignment.ReviewerID]
		if entry == nil {
			continue
		}
		switch assignment.Status {
		case domain.StatusAuto:
			entry.AutoCount++
		case domain.StatusConfirmed:
			entry.ConfirmedCount++
		case domain.StatusManual:
			entry.ManualCount++
		}
	}

	for _, reviewer := range reviewers {
		entry := byReviewer[reviewer.ID]
		entry.TotalAssigned = entry.AutoCount + entry.ConfirmedCount + entry.ManualCount
		entry.Spare = reviewer.Capacity - entry.TotalAssigned
		loads = append(loads, *entry)
	}
	sort.Slice(loads, func(i, j int) bool { return loads[i].ReviewerID < loads[j].ReviewerID })

	return domain.LoadSnapshot{
		ID:        e.nextID("snap"),
		Reason:    reason,
		TakenAt:   e.now(),
		Reviewers: loads,
	}
}
