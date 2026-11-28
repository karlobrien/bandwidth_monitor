package speedtest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/showwin/speedtest-go/speedtest"
)

func TestPickServerSkipsUnreachable(t *testing.T) {
	servers := []*speedtest.Server{
		{ID: "dead", Latency: -1},
		{ID: "slow"},
		{ID: "errored"},
		{ID: "fast"},
	}
	latency := map[string]time.Duration{"slow": 30 * time.Millisecond, "fast": 10 * time.Millisecond}
	ping := func(_ context.Context, s *speedtest.Server) error {
		if s.ID == "errored" {
			s.Latency = time.Millisecond
			return errors.New("refused")
		}
		if l, ok := latency[s.ID]; ok {
			s.Latency = l
		}
		return nil
	}

	got, err := pickServer(context.Background(), servers, ping)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "fast" {
		t.Errorf("expected fast, got %s", got.ID)
	}
}

func TestPickServerNoneReachable(t *testing.T) {
	servers := []*speedtest.Server{{ID: "dead", Latency: -1}}
	ping := func(context.Context, *speedtest.Server) error { return nil }

	if _, err := pickServer(context.Background(), servers, ping); err == nil {
		t.Error("expected an error")
	}
}

func TestCheckPhase(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	cases := []struct {
		name    string
		ctx     context.Context
		err     error
		rate    speedtest.ByteRate
		wantErr bool
	}{
		{"ok", context.Background(), nil, 1000, false},
		{"library error", context.Background(), errors.New("boom"), 1000, true},
		{"zero rate", context.Background(), nil, 0, true},
		{"sentinel rate", context.Background(), nil, -1, true},
		{"timed out", cancelled, nil, 1000, true},
	}
	for _, c := range cases {
		if err := checkPhase(c.ctx, c.err, c.rate); (err != nil) != c.wantErr {
			t.Errorf("%s: got error %v, wantErr %v", c.name, err, c.wantErr)
		}
	}
}
