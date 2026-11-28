package scheduler

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// waitFor fails the test unless n runs are reported, allowing for a slow machine.
func waitFor(t *testing.T, runs <-chan struct{}, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		select {
		case <-runs:
		case <-time.After(5 * time.Second):
			t.Fatalf("expected %d runs, got %d", n, i)
		}
	}
}

func TestScheduler(t *testing.T) {
	runs := make(chan struct{}, 100)
	s := New(10*time.Millisecond, func(context.Context) { runs <- struct{}{} })
	s.Start()
	defer s.Stop()

	waitFor(t, runs, 3)
}

func TestTriggerNow(t *testing.T) {
	runs := make(chan struct{}, 1)
	s := New(time.Hour, func(context.Context) { runs <- struct{}{} }) // Long interval
	s.Start()
	defer s.Stop()

	if !s.TriggerNow() {
		t.Fatal("expected the run to be queued")
	}
	waitFor(t, runs, 1)
}

func TestTriggerNowWhenAlreadyQueued(t *testing.T) {
	s := New(time.Hour, func(context.Context) {}) // not started, so nothing drains

	if !s.TriggerNow() {
		t.Error("expected the first run to be queued")
	}
	if s.TriggerNow() {
		t.Error("expected the second run to be refused")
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
