package web

import (
	"context"
	"embed"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed templates/*
var templates embed.FS

// static holds a vendored copy of Chart.js 4.4.1, so the dashboard works
// without an internet connection.
//
//go:embed static/*
var static embed.FS

const (
	maxResults      = 10000
	triggerCooldown = time.Minute
)

type Result struct {
	ID           int64    `json:"id"`
	Timestamp    string   `json:"timestamp"`
	DownloadMbps *float64 `json:"download_mbps"`
	UploadMbps   *float64 `json:"upload_mbps"`
	LatencyMs    *float64 `json:"latency_ms"`
	Error        *string  `json:"error"`
}

type Stats struct {
	TotalTests      int     `json:"total_tests"`
	SuccessfulTests int     `json:"successful_tests"`
	AvgDownloadMbps float64 `json:"avg_download_mbps"`
	MinDownloadMbps float64 `json:"min_download_mbps"`
	MaxDownloadMbps float64 `json:"max_download_mbps"`
	AvgUploadMbps   float64 `json:"avg_upload_mbps"`
	AvgLatencyMs    float64 `json:"avg_latency_ms"`
	// MinDownloadAt and MaxDownloadAt are RFC 3339 times, or null with no successful tests.
	MinDownloadAt *string `json:"min_download_at"`
	MaxDownloadAt *string `json:"max_download_at"`
	// AdvertisedSpeedMbps is zero when not configured.
	AdvertisedSpeedMbps float64 `json:"advertised_speed_mbps"`
}

// Bucket is the average of the usable tests in one slice of time. The speeds
// are null when the slice held only failures.
type Bucket struct {
	Start        string   `json:"start"`
	DownloadMbps *float64 `json:"download_mbps"`
	UploadMbps   *float64 `json:"upload_mbps"`
	LatencyMs    *float64 `json:"latency_ms"`
	Tests        int      `json:"tests"`
	Failed       int      `json:"failed"`
}

type Failure struct {
	ID        int64  `json:"id"`
	Timestamp string `json:"timestamp"`
	Error     string `json:"error"`
}

type History struct {
	Buckets  []Bucket  `json:"buckets"`
	Failures []Failure `json:"failures"`
}

// Info is the read-only configuration the dashboard needs.
type Info struct {
	TestIntervalSeconds int     `json:"test_interval_seconds"`
	AdvertisedSpeedMbps float64 `json:"advertised_speed_mbps"`
}

type Store interface {
	GetResults(since time.Time, limit, offset int) ([]Result, error)
	// GetStats covers the tests at or after since; a zero since covers all of them.
	GetStats(since time.Time) (*Stats, error)
	GetHistory(since time.Time, bucket time.Duration) (*History, error)
}

// TriggerFunc queues a test, reporting false if one was already waiting.
type TriggerFunc func() bool

type Server struct {
	// Info is served by /api/config. Set it before the server starts.
	Info Info

	store   Store
	trigger TriggerFunc
	handler http.Handler
	http    *http.Server

	mu          sync.Mutex
	lastTrigger time.Time
}

func NewServer(store Store, trigger TriggerFunc, addr string) *Server {
	s := &Server{
		store:   store,
		trigger: trigger,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/api/results", s.handleResults)
	mux.HandleFunc("/api/stats", s.handleStats)
	mux.HandleFunc("/api/history", s.handleHistory)
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/test", s.handleTriggerTest)
	mux.Handle("/static/", http.FileServer(http.FS(static)))
	mux.HandleFunc("/", s.handleDashboard)

	s.handler = noStore(mux)
	s.http = &http.Server{
		Addr:              addr,
		Handler:           s.handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	return s
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("ok"))
}

func (s *Server) handleResults(w http.ResponseWriter, r *http.Request) {
	limit := 100
	offset := 0

	if v := r.URL.Query().Get("limit"); v != "" {
		l, err := strconv.Atoi(v)
		if err != nil || l < 1 {
			http.Error(w, "limit must be a positive number", http.StatusBadRequest)
			return
		}
		limit = min(l, maxResults)
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		o, err := strconv.Atoi(v)
		if err != nil || o < 0 {
			http.Error(w, "offset must not be negative", http.StatusBadRequest)
			return
		}
		offset = o
	}

	since, ok := parseSince(w, r)
	if !ok {
		return
	}

	results, err := s.store.GetResults(since, limit, offset)
	if err != nil {
		internalError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

// parseSince reads the optional since parameter, answering 400 itself when it
// is not an RFC 3339 time.
func parseSince(w http.ResponseWriter, r *http.Request) (time.Time, bool) {
	v := r.URL.Query().Get("since")
	if v == "" {
		return time.Time{}, true
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		http.Error(w, "since must be an RFC 3339 time", http.StatusBadRequest)
		return time.Time{}, false
	}
	return t, true
}

// noStore stops browsers and proxies reusing a stale dashboard or reading. The
// vendored script under /static/ can be cached.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/static/") {
			w.Header().Set("Cache-Control", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	since, ok := parseSince(w, r)
	if !ok {
		return
	}
	stats, err := s.store.GetStats(since)
	if err != nil {
		internalError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

const (
	defaultBucket = time.Hour
	minBucket     = time.Minute
	maxBucket     = 31 * 24 * time.Hour
	maxFailures   = 20
)

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	since, ok := parseSince(w, r)
	if !ok {
		return
	}
	bucket := defaultBucket
	if v := r.URL.Query().Get("bucket"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || time.Duration(n)*time.Second < minBucket || time.Duration(n)*time.Second > maxBucket {
			http.Error(w, "bucket must be a number of seconds from 60 to 2678400", http.StatusBadRequest)
			return
		}
		bucket = time.Duration(n) * time.Second
	}

	history, err := s.store.GetHistory(since, bucket)
	if err != nil {
		internalError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(history)
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.Info)
}

func (s *Server) handleTriggerTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if !sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	status, ok := s.requestTest()
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(triggerCooldown.Seconds())))
		http.Error(w, "a test was requested less than a minute ago", http.StatusTooManyRequests)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{"status": status})
}

// sameOrigin stops other websites from making a visitor's browser start tests.
// It does not protect against DNS rebinding, where Origin and Host both match.
// Browsers always send Origin on cross-origin POSTs; scripts such as curl send
// none and are allowed.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}

// requestTest queues a test unless one was queued within triggerCooldown. The
// cooldown only starts when a run is actually queued, so a request that finds
// one already waiting doesn't lock out the next. The trigger doesn't block, so
// it is safe to call under the lock, which keeps concurrent requests from both
// queuing.
func (s *Server) requestTest() (status string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.lastTrigger.IsZero() && time.Since(s.lastTrigger) < triggerCooldown {
		return "", false
	}
	if s.trigger != nil && !s.trigger() {
		return "already queued", true
	}
	s.lastTrigger = time.Now()
	return "queued", true
}

func internalError(w http.ResponseWriter, err error) {
	log.Printf("Request failed: %v", err)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	content, err := templates.ReadFile("templates/dashboard.html")
	if err != nil {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html")
	w.Write(content)
}

func (s *Server) Start() error {
	return s.http.ListenAndServe()
}

// Shutdown stops accepting requests and waits for in-flight ones to finish.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}
