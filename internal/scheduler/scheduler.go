package scheduler

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"capacityq/internal/budget"
	"capacityq/internal/model"
	"capacityq/internal/store"
)

var (
	ErrQueueFull = errors.New("tenant queue full")
	ErrNotFound  = errors.New("job not found")
	ErrBadState  = errors.New("job cannot be canceled in its current state")
)

type Scheduler struct {
	cfg     Config
	budgets *budget.Manager
	store   *store.Store

	mu        sync.Mutex
	waiting   []*model.Job
	running   map[string]*model.Job
	history   []*model.Job
	all       map[string]*model.Job
	starvings []model.StarvationEvent
	usage     map[string]*model.TenantUsage
	starved   map[string]string // jobID -> open starvation event id

	seq      atomic.Uint64
	wake     chan struct{}
	stopOnce sync.Once
	stopCh   chan struct{}
	doneCh   chan struct{}
	dirty    atomic.Bool

	now func() time.Time
}

func New(cfg Config, budgets *budget.Manager, st *store.Store) *Scheduler {
	if cfg.TickInterval <= 0 {
		cfg = DefaultConfig()
	}
	s := &Scheduler{
		cfg:     cfg,
		budgets: budgets,
		store:   st,
		running: map[string]*model.Job{},
		all:     map[string]*model.Job{},
		usage:   map[string]*model.TenantUsage{},
		starved: map[string]string{},
		wake:    make(chan struct{}, 1),
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
		now:     time.Now,
	}
	return s
}

func (s *Scheduler) Start() error {
	if err := s.load(); err != nil {
		return err
	}
	go s.admitLoop()
	go s.saveLoop()
	return nil
}

func (s *Scheduler) Stop() error {
	s.stopOnce.Do(func() { close(s.stopCh) })
	<-s.doneCh
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

func (s *Scheduler) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Scheduler) newID(prefix string) string {
	n := s.seq.Add(1)
	return fmt.Sprintf("%s-%d-%d", prefix, s.now().UnixMilli(), n)
}

func (s *Scheduler) admitLoop() {
	defer close(s.doneCh)
	ticker := time.NewTicker(s.cfg.TickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.tick()
		case <-s.wake:
			s.tick()
		}
	}
}

func (s *Scheduler) saveLoop() {
	ticker := time.NewTicker(s.cfg.SaveInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			if !s.dirty.Swap(false) {
				continue
			}
			s.mu.Lock()
			err := s.saveLocked()
			s.mu.Unlock()
			if err != nil {
				s.dirty.Store(true)
			}
		}
	}
}
