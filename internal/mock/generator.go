package mock

import (
	"math/rand/v2"
	"sync"
	"time"

	"capacityq/internal/budget"
	"capacityq/internal/model"
	"capacityq/internal/scheduler"
)

type Config struct {
	Interval    time.Duration
	MinDuration time.Duration
	MaxDuration time.Duration
	JobsPerTick int
}

func DefaultConfig() Config {
	return Config{
		Interval:    700 * time.Millisecond,
		MinDuration: 800 * time.Millisecond,
		MaxDuration: 4 * time.Second,
		JobsPerTick: 2,
	}
}

// Generator produces synthetic plan-consumption traffic entirely in the
// local process. No external service or SDK is involved.
type Generator struct {
	cfg    Config
	sch    *scheduler.Scheduler
	budget *budget.Manager
	rng    *rand.Rand

	mu      sync.Mutex
	running bool
	stopCh  chan struct{}
	doneCh  chan struct{}
	total   int64
}

func New(cfg Config, sch *scheduler.Scheduler, bm *budget.Manager) *Generator {
	if cfg.Interval <= 0 {
		cfg = DefaultConfig()
	}
	return &Generator{
		cfg:    cfg,
		sch:    sch,
		budget: bm,
		rng:    rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 1)),
	}
}

func (g *Generator) Running() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.running
}

func (g *Generator) Submitted() int64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.total
}

func (g *Generator) Start() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running {
		return false
	}
	g.running = true
	g.stopCh = make(chan struct{})
	g.doneCh = make(chan struct{})
	go g.loop(g.stopCh, g.doneCh)
	return true
}

func (g *Generator) Stop() bool {
	g.mu.Lock()
	if !g.running {
		g.mu.Unlock()
		return false
	}
	stop, done := g.stopCh, g.doneCh
	g.running = false
	g.mu.Unlock()
	close(stop)
	<-done
	return true
}

func (g *Generator) loop(stopCh, doneCh chan struct{}) {
	defer close(doneCh)
	ticker := time.NewTicker(g.cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			g.generateBatch()
		}
	}
}

func (g *Generator) generateBatch() {
	tenants := g.budget.Tenants()
	if len(tenants) == 0 {
		return
	}
	for i := 0; i < g.cfg.JobsPerTick; i++ {
		tenant := tenants[g.rng.IntN(len(tenants))]
		if !tenant.Active {
			continue
		}
		durRange := g.cfg.MaxDuration.Milliseconds() - g.cfg.MinDuration.Milliseconds()
		duration := g.cfg.MinDuration.Milliseconds()
		if durRange > 0 {
			duration += g.rng.Int64N(durRange)
		}
		_, _ = g.sch.Submit(scheduler.SubmitRequest{
			TenantID:   tenant.ID,
			Priority:   g.randomPriority(),
			DurationMS: duration,
			Mock:       true,
		})
		g.mu.Lock()
		g.total++
		g.mu.Unlock()
	}
}

func (g *Generator) randomPriority() model.Priority {
	priorities := []model.Priority{
		model.PriorityLow,
		model.PriorityNormal,
		model.PriorityNormal,
		model.PriorityHigh,
		model.PriorityCritical,
	}
	return priorities[g.rng.IntN(len(priorities))]
}

// Burst submits n mock jobs immediately, useful for demos and tests that
// need to saturate the budget without waiting for the ticker.
func (g *Generator) Burst(n int) int {
	tenants := g.budget.Tenants()
	if len(tenants) == 0 || n <= 0 {
		return 0
	}
	submitted := 0
	for i := 0; i < n; i++ {
		tenant := tenants[g.rng.IntN(len(tenants))]
		if !tenant.Active {
			continue
		}
		_, err := g.sch.Submit(scheduler.SubmitRequest{
			TenantID:   tenant.ID,
			Priority:   g.randomPriority(),
			DurationMS: g.cfg.MinDuration.Milliseconds() + g.rng.Int64N(g.cfg.MaxDuration.Milliseconds()-g.cfg.MinDuration.Milliseconds()),
			Mock:       true,
		})
		if err == nil {
			submitted++
		}
	}
	g.mu.Lock()
	g.total += int64(submitted)
	g.mu.Unlock()
	return submitted
}
