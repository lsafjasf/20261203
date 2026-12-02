package scheduler

import (
	"sort"
	"time"

	"capacityq/internal/model"
)

// AgingScore grows the effective priority of every waiting job while it
// waits. A low-priority job overtakes a fresh higher-priority job once it
// has waited long enough, which gives every task a finite wait bound:
// reordering can never starve a tenant's task indefinitely.
func AgingScore(j *model.Job, now time.Time, agingPerSecond int) int {
	if agingPerSecond <= 0 {
		agingPerSecond = 2
	}
	waited := now.Sub(j.SubmittedAt)
	if waited < 0 {
		waited = 0
	}
	return j.Priority.Base() + int(waited/time.Second)*agingPerSecond
}

// RankWaiting returns jobs ordered for admission: highest effective
// priority first, then earliest submission (FIFO), then id for stable
// deterministic ordering.
func RankWaiting(jobs []*model.Job, now time.Time, agingPerSecond int) []*model.Job {
	ranked := make([]*model.Job, len(jobs))
	copy(ranked, jobs)
	sort.SliceStable(ranked, func(a, b int) bool {
		sa := AgingScore(ranked[a], now, agingPerSecond)
		sb := AgingScore(ranked[b], now, agingPerSecond)
		if sa != sb {
			return sa > sb
		}
		if !ranked[a].SubmittedAt.Equal(ranked[b].SubmittedAt) {
			return ranked[a].SubmittedAt.Before(ranked[b].SubmittedAt)
		}
		return ranked[a].ID < ranked[b].ID
	})
	return ranked
}
