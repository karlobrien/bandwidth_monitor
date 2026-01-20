package scheduler

import (
	"sync"
	"time"
)

type Scheduler struct {
	interval time.Duration
	fn       func()
	stop     chan struct{}
	trigger  chan struct{}
	wg       sync.WaitGroup
	running  bool
	mu       sync.Mutex
}

func New(interval time.Duration, fn func()) *Scheduler {
	return &Scheduler{
		interval: interval,
		fn:       fn,
		stop:     make(chan struct{}),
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
			s.fn()
		case <-s.trigger:
			s.fn()
		case <-s.stop:
			return
		}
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

	close(s.stop)
	s.wg.Wait()
}

func (s *Scheduler) TriggerNow() {
	select {
	case s.trigger <- struct{}{}:
	default:
		// Already triggered, skip
	}
}

func (s *Scheduler) GetInterval() time.Duration {
	return s.interval
}
