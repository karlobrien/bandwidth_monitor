package scheduler

import (
	"context"
	"sync"
	"time"
)

type Scheduler struct {
	interval time.Duration
	fn       func(context.Context)
	ctx      context.Context
	cancel   context.CancelFunc
	trigger  chan struct{}
	wg       sync.WaitGroup
	running  bool
	mu       sync.Mutex
}

// New returns a scheduler that runs fn one call at a time. The context passed to
// fn is cancelled by Stop.
func New(interval time.Duration, fn func(context.Context)) *Scheduler {
	ctx, cancel := context.WithCancel(context.Background())
	return &Scheduler{
		interval: interval,
		fn:       fn,
		ctx:      ctx,
		cancel:   cancel,
		trigger:  make(chan struct{}, 1),
	}
}

func (s *Scheduler) Start() {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()

	s.wg.Add(1)
	go s.run()
}

func (s *Scheduler) run() {
	defer s.wg.Done()
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
		case <-s.trigger:
		case <-s.ctx.Done():
			return
		}
		// select picks at random, so don't start work after Stop.
		if s.ctx.Err() != nil {
			return
		}
		s.fn(s.ctx)
	}
}

func (s *Scheduler) Stop() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	s.running = false
	s.mu.Unlock()

	s.cancel()
	s.wg.Wait()
}

// TriggerNow queues a run. It reports false if one was already waiting.
func (s *Scheduler) TriggerNow() bool {
	select {
	case s.trigger <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *Scheduler) GetInterval() time.Duration {
	return s.interval
}
