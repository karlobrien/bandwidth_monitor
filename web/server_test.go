package web

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type mockStore struct{}

func (m *mockStore) GetResults(since time.Time, limit, offset int) ([]Result, error) {
	return []Result{}, nil
}

func (m *mockStore) GetStats() (*Stats, error) {
	return &Stats{}, nil
}

func TestHealthEndpoint(t *testing.T) {
	srv := NewServer(&mockStore{}, nil, ":8080")

	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()

	srv.handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func serve(s *Server, method, target, origin string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, req)
	return w
}

func TestTriggerProtection(t *testing.T) {
	calls := 0
	srv := NewServer(&mockStore{}, func() bool { calls++; return true }, ":8080")

	steps := []struct {
		method, origin string
		want           int
	}{
		{"GET", "", http.StatusMethodNotAllowed},
		{"POST", "http://evil.example", http.StatusForbidden},
		{"POST", "null", http.StatusForbidden},
		{"POST", "http://example.com", http.StatusAccepted}, // httptest's default Host
		{"POST", "", http.StatusTooManyRequests},
	}
	for _, step := range steps {
		if got := serve(srv, step.method, "/api/test", step.origin).Code; got != step.want {
			t.Errorf("%s origin %q: got %d, want %d", step.method, step.origin, got, step.want)
		}
	}
	if calls != 1 {
		t.Errorf("expected 1 trigger, got %d", calls)
	}
}

func TestResultsParameters(t *testing.T) {
	srv := NewServer(&mockStore{}, nil, ":8080")
	cases := map[string]int{
		"":           http.StatusOK,
		"?limit=50":  http.StatusOK,
		"?limit=-1":  http.StatusBadRequest,
		"?limit=abc": http.StatusBadRequest,
		"?offset=-5": http.StatusBadRequest,

		"?since=2026-01-02T03:04:05.000Z": http.StatusOK,
		"?since=yesterday":                http.StatusBadRequest,
	}
	for query, want := range cases {
		if got := serve(srv, "GET", "/api/results"+query, "").Code; got != want {
			t.Errorf("%q: got %d, want %d", query, got, want)
		}
	}
}

func TestChartIsServedLocally(t *testing.T) {
	srv := NewServer(&mockStore{}, nil, ":8080")
	w := serve(srv, "GET", "/static/chart.umd.js", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Chart.js v4.4.1") {
		t.Errorf("chart not served: %d", w.Code)
	}
}

type failingStore struct{ mockStore }

func (f *failingStore) GetStats() (*Stats, error) {
	return nil, errors.New("secret path /var/db")
}

func TestStatsEndpoint(t *testing.T) {
	ok := serve(NewServer(&mockStore{}, nil, ":8080"), "GET", "/api/stats", "")
	if ok.Code != http.StatusOK || !strings.Contains(ok.Body.String(), `"total_tests":0`) {
		t.Errorf("unexpected response: %d %s", ok.Code, ok.Body)
	}

	failed := serve(NewServer(&failingStore{}, nil, ":8080"), "GET", "/api/stats", "")
	if failed.Code != http.StatusInternalServerError || strings.Contains(failed.Body.String(), "secret") {
		t.Errorf("database error leaked: %d %s", failed.Code, failed.Body)
	}
}

// A request that finds a run already queued must not start the cooldown.
func TestCooldownStartsOnlyWhenQueued(t *testing.T) {
	queued := false
	srv := NewServer(&mockStore{}, func() bool { return queued }, ":8080")

	if w := serve(srv, "POST", "/api/test", ""); w.Code != http.StatusAccepted || !strings.Contains(w.Body.String(), "already queued") {
		t.Fatalf("got %d %q, want 202 already queued", w.Code, w.Body.String())
	}

	queued = true
	if got := serve(srv, "POST", "/api/test", "").Code; got != http.StatusAccepted {
		t.Errorf("after an already-queued request got %d, want 202", got)
	}
	if got := serve(srv, "POST", "/api/test", "").Code; got != http.StatusTooManyRequests {
		t.Errorf("after a queued request got %d, want 429", got)
	}
}
