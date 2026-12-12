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

func (m *mockStore) GetStats(since time.Time) (*Stats, error) {
	return &Stats{}, nil
}

func (m *mockStore) GetHistory(since time.Time, bucket time.Duration) (*History, error) {
	return &History{Buckets: []Bucket{}, Failures: []Failure{}}, nil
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

func (f *failingStore) GetStats(since time.Time) (*Stats, error) {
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

func TestRangeParameters(t *testing.T) {
	srv := NewServer(&mockStore{}, nil, ":8080")
	cases := map[string]int{
		"/api/stats?since=2026-01-02T03:04:05Z":   http.StatusOK,
		"/api/stats?since=yesterday":              http.StatusBadRequest,
		"/api/history":                            http.StatusOK,
		"/api/history?since=2026-01-02T03:04:05Z": http.StatusOK,
		"/api/history?bucket=21600":               http.StatusOK,
		"/api/history?bucket=30":                  http.StatusBadRequest,
		"/api/history?bucket=99999999":            http.StatusBadRequest,
		"/api/history?bucket=abc":                 http.StatusBadRequest,
		"/api/history?since=bad":                  http.StatusBadRequest,
	}
	for target, want := range cases {
		if got := serve(srv, "GET", target, "").Code; got != want {
			t.Errorf("%s: got %d, want %d", target, got, want)
		}
	}
}

func TestConfigEndpointAndCaching(t *testing.T) {
	srv := NewServer(&mockStore{}, nil, ":8080")
	srv.Info = Info{TestIntervalSeconds: 3600, AdvertisedSpeedMbps: 160}

	w := serve(srv, "GET", "/api/config", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"test_interval_seconds":3600`) || !strings.Contains(w.Body.String(), `"advertised_speed_mbps":160`) {
		t.Errorf("unexpected config: %d %s", w.Code, w.Body)
	}
	for _, target := range []string{"/", "/api/config", "/api/results"} {
		if got := serve(srv, "GET", target, "").Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("%s: Cache-Control %q, want no-cache", target, got)
		}
	}
	if got := serve(srv, "GET", "/static/chart.umd.js", "").Header().Get("Cache-Control"); got != "" {
		t.Errorf("static files should stay cacheable, got %q", got)
	}
}

type historyStore struct{ mockStore }

func (h *historyStore) GetHistory(since time.Time, bucket time.Duration) (*History, error) {
	dl := 100.5
	return &History{
		Buckets:  []Bucket{{Start: "2026-01-02T00:00:00Z", DownloadMbps: &dl, Tests: 3, Failed: 1}},
		Failures: []Failure{{ID: 7, Timestamp: "2026-01-02T01:00:00Z", Error: "timeout"}},
	}, nil
}

func TestHistoryResponseShape(t *testing.T) {
	w := serve(NewServer(&historyStore{}, nil, ":8080"), "GET", "/api/history?bucket=3600", "")
	body := w.Body.String()
	for _, want := range []string{
		`"buckets":[{"start":"2026-01-02T00:00:00Z","download_mbps":100.5,"upload_mbps":null,"latency_ms":null,"tests":3,"failed":1}]`,
		`"failures":[{"id":7,"timestamp":"2026-01-02T01:00:00Z","error":"timeout"}]`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("response missing %s\ngot %s", want, body)
		}
	}
	if got := serve(NewServer(&mockStore{}, nil, ":8080"), "GET", "/api/history", "").Body.String(); !strings.Contains(got, `"buckets":[]`) || !strings.Contains(got, `"failures":[]`) {
		t.Errorf("empty history must serialise as arrays, got %s", got)
	}
}
