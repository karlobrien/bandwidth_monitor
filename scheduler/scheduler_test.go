package scheduler

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestScheduler(t *testing.T) {
	var count int32

	testFunc := func(context.Context) {
		atomic.AddInt32(&count, 1)
	}

	s := New(50*time.Millisecond, testFunc)
	s.Start()

	time.Sleep(130 * time.Millisecond)
	s.Stop()

	// Should have run 2-3 times in 130ms with 50ms interval
	c := atomic.LoadInt32(&count)
	if c < 2 || c > 3 {
		t.Errorf("expected 2-3 runs, got %d", c)
	}
}

func TestTriggerNow(t *testing.T) {
	var count int32

	testFunc := func(context.Context) {
		atomic.AddInt32(&count, 1)
	}

	s := New(time.Hour, testFunc) // Long interval
	s.Start()
	defer s.Stop()

	s.TriggerNow()
	time.Sleep(10 * time.Millisecond)

	c := atomic.LoadInt32(&count)
	if c != 1 {
		t.Errorf("expected 1 run after trigger, got %d", c)
	}
}

func TestRunsNeverOverlapAndStopCancels(t *testing.T) {
	started := make(chan struct{}, 2)
	var active, overlapped int32

	s := New(time.Millisecond, func(ctx context.Context) {
		if atomic.AddInt32(&active, 1) > 1 {
			atomic.StoreInt32(&overlapped, 1)
		}
		defer atomic.AddInt32(&active, -1)
		started <- struct{}{}
		<-ctx.Done()
	})
	s.Start()
	s.TriggerNow()
	<-started
	s.TriggerNow()

	done := make(chan struct{})
	go func() { s.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Stop did not cancel the running function")
	}
	if atomic.LoadInt32(&overlapped) != 0 {
		t.Error("runs overlapped")
	}
}
