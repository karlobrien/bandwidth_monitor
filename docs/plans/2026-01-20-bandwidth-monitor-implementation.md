# Bandwidth Monitor Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Build a Go application that monitors broadband speeds using fast.com, stores results in SQLite, and displays them via a web dashboard.

**Architecture:** Single binary monolith with scheduler, storage, and web server components. Scheduler triggers fast.com tests at configurable intervals. Results stored in SQLite. Web server serves dashboard and REST API.

**Tech Stack:** Go 1.21+, SQLite3, Chart.js, HTML/CSS/JS

---

### Task 1: Project Setup

**Files:**
- Create: `go.mod`
- Create: `.gitignore`
- Create: `main.go`

**Step 1: Initialize Go module**

Run: `go mod init github.com/obrienk/bandwidth-monitor`
Expected: `go.mod` file created

**Step 2: Create .gitignore**

```gitignore
# Binaries
bandwidth-monitor
*.exe

# Database
*.db

# IDE
.idea/
.vscode/
*.swp

# Config (user-specific)
config.yaml

# OS
.DS_Store
```

**Step 3: Create minimal main.go**

```go
package main

import "fmt"

func main() {
	fmt.Println("Bandwidth Monitor starting...")
}
```

**Step 4: Verify it compiles**

Run: `go build -o bandwidth-monitor .`
Expected: Binary created, no errors

**Step 5: Commit**

```bash
git add go.mod .gitignore main.go
git commit -m "feat: initialize Go project structure"
```

---

### Task 2: Configuration Module

**Files:**
- Create: `config/config.go`
- Create: `config/config_test.go`

**Step 1: Write the failing test**

```go
package config

import (
	"os"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	// Clear any env vars
	os.Unsetenv("TEST_INTERVAL")
	os.Unsetenv("DB_PATH")
	os.Unsetenv("PORT")

	cfg := Load()

	if cfg.TestInterval != time.Hour {
		t.Errorf("expected TestInterval 1h, got %v", cfg.TestInterval)
	}
	if cfg.DBPath != "./bandwidth.db" {
		t.Errorf("expected DBPath ./bandwidth.db, got %s", cfg.DBPath)
	}
	if cfg.Port != 8080 {
		t.Errorf("expected Port 8080, got %d", cfg.Port)
	}
	if cfg.RunOnStartup != true {
		t.Errorf("expected RunOnStartup true, got %v", cfg.RunOnStartup)
	}
}

func TestLoadFromEnv(t *testing.T) {
	os.Setenv("TEST_INTERVAL", "30m")
	os.Setenv("DB_PATH", "/data/test.db")
	os.Setenv("PORT", "9090")
	os.Setenv("RUN_ON_STARTUP", "false")
	os.Setenv("ADVERTISED_SPEED_MBPS", "100")
	defer func() {
		os.Unsetenv("TEST_INTERVAL")
		os.Unsetenv("DB_PATH")
		os.Unsetenv("PORT")
		os.Unsetenv("RUN_ON_STARTUP")
		os.Unsetenv("ADVERTISED_SPEED_MBPS")
	}()

	cfg := Load()

	if cfg.TestInterval != 30*time.Minute {
		t.Errorf("expected TestInterval 30m, got %v", cfg.TestInterval)
	}
	if cfg.DBPath != "/data/test.db" {
		t.Errorf("expected DBPath /data/test.db, got %s", cfg.DBPath)
	}
	if cfg.Port != 9090 {
		t.Errorf("expected Port 9090, got %d", cfg.Port)
	}
	if cfg.RunOnStartup != false {
		t.Errorf("expected RunOnStartup false, got %v", cfg.RunOnStartup)
	}
	if cfg.AdvertisedSpeedMbps != 100.0 {
		t.Errorf("expected AdvertisedSpeedMbps 100, got %f", cfg.AdvertisedSpeedMbps)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./config/...`
Expected: FAIL - package not found

**Step 3: Write implementation**

```go
package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	TestInterval        time.Duration
	DBPath              string
	Port                int
	RunOnStartup        bool
	AdvertisedSpeedMbps float64
}

func Load() *Config {
	cfg := &Config{
		TestInterval: time.Hour,
		DBPath:       "./bandwidth.db",
		Port:         8080,
		RunOnStartup: true,
	}

	if v := os.Getenv("TEST_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.TestInterval = d
		}
	}

	if v := os.Getenv("DB_PATH"); v != "" {
		cfg.DBPath = v
	}

	if v := os.Getenv("PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			cfg.Port = p
		}
	}

	if v := os.Getenv("RUN_ON_STARTUP"); v == "false" {
		cfg.RunOnStartup = false
	}

	if v := os.Getenv("ADVERTISED_SPEED_MBPS"); v != "" {
		if s, err := strconv.ParseFloat(v, 64); err == nil {
			cfg.AdvertisedSpeedMbps = s
		}
	}

	return cfg
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./config/...`
Expected: PASS

**Step 5: Commit**

```bash
git add config/
git commit -m "feat: add configuration module with env var support"
```

---

### Task 3: Storage Module - Schema and Connection

**Files:**
- Create: `storage/sqlite.go`
- Create: `storage/sqlite_test.go`

**Step 1: Add SQLite dependency**

Run: `go get github.com/mattn/go-sqlite3`
Expected: Dependency added to go.mod

**Step 2: Write the failing test for database initialization**

```go
package storage

import (
	"os"
	"testing"
)

func TestNewDB(t *testing.T) {
	dbPath := "./test_bandwidth.db"
	defer os.Remove(dbPath)

	db, err := NewDB(dbPath)
	if err != nil {
		t.Fatalf("failed to create db: %v", err)
	}
	defer db.Close()

	// Verify table exists by querying it
	_, err = db.db.Exec("SELECT id, timestamp, download_mbps, upload_mbps, latency_ms, error FROM speed_tests LIMIT 1")
	if err != nil {
		t.Fatalf("speed_tests table not created: %v", err)
	}
}
```

**Step 3: Run test to verify it fails**

Run: `go test ./storage/...`
Expected: FAIL - package not found

**Step 4: Write implementation**

```go
package storage

import (
	"database/sql"

	_ "github.com/mattn/go-sqlite3"
)

type DB struct {
	db *sql.DB
}

func NewDB(path string) (*DB, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		return nil, err
	}

	if err := createSchema(db); err != nil {
		return nil, err
	}

	return &DB{db: db}, nil
}

func createSchema(db *sql.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS speed_tests (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		timestamp DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		download_mbps REAL,
		upload_mbps REAL,
		latency_ms REAL,
		error TEXT
	);
	CREATE INDEX IF NOT EXISTS idx_speed_tests_timestamp ON speed_tests(timestamp);
	`
	_, err := db.Exec(schema)
	return err
}

func (d *DB) Close() error {
	return d.db.Close()
}
```

**Step 5: Run test to verify it passes**

Run: `go test ./storage/...`
Expected: PASS

**Step 6: Commit**

```bash
git add storage/ go.mod go.sum
git commit -m "feat: add storage module with SQLite schema"
```

---

### Task 4: Storage Module - Insert and Query

**Files:**
- Modify: `storage/sqlite.go`
- Modify: `storage/sqlite_test.go`

**Step 1: Write the failing test for insert and query**

Add to `storage/sqlite_test.go`:

```go
func TestInsertAndGetResults(t *testing.T) {
	dbPath := "./test_bandwidth.db"
	defer os.Remove(dbPath)

	db, err := NewDB(dbPath)
	if err != nil {
		t.Fatalf("failed to create db: %v", err)
	}
	defer db.Close()

	// Insert a successful result
	result := &SpeedTestResult{
		DownloadMbps: floatPtr(95.5),
		UploadMbps:   floatPtr(10.2),
		LatencyMs:    floatPtr(15.0),
	}
	err = db.Insert(result)
	if err != nil {
		t.Fatalf("failed to insert: %v", err)
	}

	// Insert a failed result
	failedResult := &SpeedTestResult{
		Error: stringPtr("connection timeout"),
	}
	err = db.Insert(failedResult)
	if err != nil {
		t.Fatalf("failed to insert failed result: %v", err)
	}

	// Query results
	results, err := db.GetResults(10, 0)
	if err != nil {
		t.Fatalf("failed to get results: %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	// Most recent first (failed result)
	if results[0].Error == nil || *results[0].Error != "connection timeout" {
		t.Errorf("expected first result to be failed")
	}

	// Second result (successful)
	if results[1].DownloadMbps == nil || *results[1].DownloadMbps != 95.5 {
		t.Errorf("expected download 95.5, got %v", results[1].DownloadMbps)
	}
}

func floatPtr(f float64) *float64 { return &f }
func stringPtr(s string) *string  { return &s }
```

**Step 2: Run test to verify it fails**

Run: `go test ./storage/...`
Expected: FAIL - SpeedTestResult undefined

**Step 3: Write implementation**

Add to `storage/sqlite.go`:

```go
import (
	"database/sql"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type SpeedTestResult struct {
	ID           int64
	Timestamp    time.Time
	DownloadMbps *float64
	UploadMbps   *float64
	LatencyMs    *float64
	Error        *string
}

func (d *DB) Insert(result *SpeedTestResult) error {
	_, err := d.db.Exec(
		`INSERT INTO speed_tests (download_mbps, upload_mbps, latency_ms, error) VALUES (?, ?, ?, ?)`,
		result.DownloadMbps, result.UploadMbps, result.LatencyMs, result.Error,
	)
	return err
}

func (d *DB) GetResults(limit, offset int) ([]SpeedTestResult, error) {
	rows, err := d.db.Query(
		`SELECT id, timestamp, download_mbps, upload_mbps, latency_ms, error
		 FROM speed_tests ORDER BY timestamp DESC LIMIT ? OFFSET ?`,
		limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []SpeedTestResult
	for rows.Next() {
		var r SpeedTestResult
		err := rows.Scan(&r.ID, &r.Timestamp, &r.DownloadMbps, &r.UploadMbps, &r.LatencyMs, &r.Error)
		if err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, rows.Err()
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./storage/...`
Expected: PASS

**Step 5: Commit**

```bash
git add storage/
git commit -m "feat: add insert and query methods to storage"
```

---

### Task 5: Storage Module - Statistics

**Files:**
- Modify: `storage/sqlite.go`
- Modify: `storage/sqlite_test.go`

**Step 1: Write the failing test for statistics**

Add to `storage/sqlite_test.go`:

```go
func TestGetStats(t *testing.T) {
	dbPath := "./test_bandwidth.db"
	defer os.Remove(dbPath)

	db, err := NewDB(dbPath)
	if err != nil {
		t.Fatalf("failed to create db: %v", err)
	}
	defer db.Close()

	// Insert test data
	speeds := []float64{90.0, 95.0, 100.0, 85.0, 92.0}
	for _, s := range speeds {
		db.Insert(&SpeedTestResult{DownloadMbps: floatPtr(s)})
	}
	// Insert one failure
	db.Insert(&SpeedTestResult{Error: stringPtr("timeout")})

	stats, err := db.GetStats()
	if err != nil {
		t.Fatalf("failed to get stats: %v", err)
	}

	if stats.TotalTests != 6 {
		t.Errorf("expected 6 total tests, got %d", stats.TotalTests)
	}
	if stats.SuccessfulTests != 5 {
		t.Errorf("expected 5 successful tests, got %d", stats.SuccessfulTests)
	}
	if stats.AvgDownloadMbps != 92.4 {
		t.Errorf("expected avg 92.4, got %f", stats.AvgDownloadMbps)
	}
	if stats.MinDownloadMbps != 85.0 {
		t.Errorf("expected min 85, got %f", stats.MinDownloadMbps)
	}
	if stats.MaxDownloadMbps != 100.0 {
		t.Errorf("expected max 100, got %f", stats.MaxDownloadMbps)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./storage/...`
Expected: FAIL - Stats undefined

**Step 3: Write implementation**

Add to `storage/sqlite.go`:

```go
type Stats struct {
	TotalTests       int
	SuccessfulTests  int
	AvgDownloadMbps  float64
	MinDownloadMbps  float64
	MaxDownloadMbps  float64
	AvgUploadMbps    float64
	AvgLatencyMs     float64
}

func (d *DB) GetStats() (*Stats, error) {
	var stats Stats

	err := d.db.QueryRow(`SELECT COUNT(*) FROM speed_tests`).Scan(&stats.TotalTests)
	if err != nil {
		return nil, err
	}

	err = d.db.QueryRow(`SELECT COUNT(*) FROM speed_tests WHERE error IS NULL`).Scan(&stats.SuccessfulTests)
	if err != nil {
		return nil, err
	}

	row := d.db.QueryRow(`
		SELECT
			COALESCE(AVG(download_mbps), 0),
			COALESCE(MIN(download_mbps), 0),
			COALESCE(MAX(download_mbps), 0),
			COALESCE(AVG(upload_mbps), 0),
			COALESCE(AVG(latency_ms), 0)
		FROM speed_tests WHERE error IS NULL
	`)
	err = row.Scan(
		&stats.AvgDownloadMbps,
		&stats.MinDownloadMbps,
		&stats.MaxDownloadMbps,
		&stats.AvgUploadMbps,
		&stats.AvgLatencyMs,
	)
	if err != nil {
		return nil, err
	}

	return &stats, nil
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./storage/...`
Expected: PASS

**Step 5: Commit**

```bash
git add storage/
git commit -m "feat: add statistics queries to storage"
```

---

### Task 6: Speed Test Module

**Files:**
- Create: `speedtest/fast.go`
- Create: `speedtest/fast_test.go`

**Step 1: Write the test (integration test - may be skipped in CI)**

```go
package speedtest

import (
	"testing"
	"time"
)

func TestRunSpeedTest(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	result, err := Run(60 * time.Second)
	if err != nil {
		t.Fatalf("speed test failed: %v", err)
	}

	if result.DownloadMbps == nil {
		t.Error("expected download speed")
	}

	if *result.DownloadMbps <= 0 {
		t.Errorf("expected positive download speed, got %f", *result.DownloadMbps)
	}

	t.Logf("Download: %.2f Mbps", *result.DownloadMbps)
}

func TestParseOutput(t *testing.T) {
	tests := []struct {
		name     string
		output   string
		expected float64
		hasError bool
	}{
		{
			name:     "simple output",
			output:   "92.5 Mbps",
			expected: 92.5,
		},
		{
			name:     "with extra text",
			output:   "Speed: 150.25 Mbps download",
			expected: 150.25,
		},
		{
			name:     "no match",
			output:   "error connecting",
			hasError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			speed, err := parseSpeed(tc.output)
			if tc.hasError {
				if err == nil {
					t.Error("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if speed != tc.expected {
				t.Errorf("expected %f, got %f", tc.expected, speed)
			}
		})
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./speedtest/... -short`
Expected: FAIL - package not found

**Step 3: Write implementation**

```go
package speedtest

import (
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

type Result struct {
	DownloadMbps *float64
	Error        *string
}

func Run(timeout time.Duration) (*Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Try fast-cli (npm package) first, fall back to curl-based approach
	cmd := exec.CommandContext(ctx, "fast", "--single-line")
	output, err := cmd.CombinedOutput()

	if err != nil {
		// If fast-cli not available, try alternative
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			errStr := "timeout"
			return &Result{Error: &errStr}, nil
		}
		errStr := err.Error()
		return &Result{Error: &errStr}, nil
	}

	speed, err := parseSpeed(string(output))
	if err != nil {
		errStr := "failed to parse output: " + string(output)
		return &Result{Error: &errStr}, nil
	}

	return &Result{DownloadMbps: &speed}, nil
}

var speedRegex = regexp.MustCompile(`(\d+\.?\d*)\s*Mbps`)

func parseSpeed(output string) (float64, error) {
	matches := speedRegex.FindStringSubmatch(output)
	if len(matches) < 2 {
		return 0, errors.New("no speed found in output")
	}
	return strconv.ParseFloat(matches[1], 64)
}
```

**Step 4: Run test to verify parsing works**

Run: `go test ./speedtest/... -short`
Expected: PASS (integration test skipped)

**Step 5: Commit**

```bash
git add speedtest/
git commit -m "feat: add speed test module with fast-cli integration"
```

---

### Task 7: Scheduler Module

**Files:**
- Create: `scheduler/scheduler.go`
- Create: `scheduler/scheduler_test.go`

**Step 1: Write the failing test**

```go
package scheduler

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestScheduler(t *testing.T) {
	var count int32

	testFunc := func() {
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

	testFunc := func() {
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
```

**Step 2: Run test to verify it fails**

Run: `go test ./scheduler/...`
Expected: FAIL - package not found

**Step 3: Write implementation**

```go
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
```

**Step 4: Run test to verify it passes**

Run: `go test ./scheduler/...`
Expected: PASS

**Step 5: Commit**

```bash
git add scheduler/
git commit -m "feat: add scheduler module for periodic test execution"
```

---

### Task 8: Web Server - Basic Setup

**Files:**
- Create: `web/server.go`
- Create: `web/server_test.go`

**Step 1: Write the failing test**

```go
package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

type mockStore struct{}

func (m *mockStore) GetResults(limit, offset int) ([]Result, error) {
	return []Result{}, nil
}

func (m *mockStore) GetStats() (*Stats, error) {
	return &Stats{}, nil
}

func TestHealthEndpoint(t *testing.T) {
	srv := NewServer(&mockStore{}, nil, 8080)

	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()

	srv.handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./web/...`
Expected: FAIL - package not found

**Step 3: Write implementation**

```go
package web

import (
	"encoding/json"
	"net/http"
	"strconv"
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
	TotalTests       int     `json:"total_tests"`
	SuccessfulTests  int     `json:"successful_tests"`
	AvgDownloadMbps  float64 `json:"avg_download_mbps"`
	MinDownloadMbps  float64 `json:"min_download_mbps"`
	MaxDownloadMbps  float64 `json:"max_download_mbps"`
	AvgUploadMbps    float64 `json:"avg_upload_mbps"`
	AvgLatencyMs     float64 `json:"avg_latency_ms"`
}

type Store interface {
	GetResults(limit, offset int) ([]Result, error)
	GetStats() (*Stats, error)
}

type TriggerFunc func()

type Server struct {
	store   Store
	trigger TriggerFunc
	port    int
	handler http.Handler
}

func NewServer(store Store, trigger TriggerFunc, port int) *Server {
	s := &Server{
		store:   store,
		trigger: trigger,
		port:    port,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/api/results", s.handleResults)
	mux.HandleFunc("/api/stats", s.handleStats)
	mux.HandleFunc("/api/test", s.handleTriggerTest)
	mux.HandleFunc("/", s.handleDashboard)

	s.handler = mux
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
		if l, err := strconv.Atoi(v); err == nil {
			limit = l
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if o, err := strconv.Atoi(v); err == nil {
			offset = o
		}
	}

	results, err := s.store.GetResults(limit, offset)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.GetStats()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func (s *Server) handleTriggerTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if s.trigger != nil {
		s.trigger()
	}

	w.WriteHeader(http.StatusAccepted)
	w.Write([]byte(`{"status":"triggered"}`))
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	// Will be implemented in Task 9
	w.Write([]byte("Dashboard coming soon"))
}

func (s *Server) Start() error {
	return http.ListenAndServe(":"+strconv.Itoa(s.port), s.handler)
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./web/...`
Expected: PASS

**Step 5: Commit**

```bash
git add web/
git commit -m "feat: add web server with API endpoints"
```

---

### Task 9: Dashboard HTML Template

**Files:**
- Create: `web/templates/dashboard.html`
- Modify: `web/server.go`

**Step 1: Create the dashboard template**

```html
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Bandwidth Monitor</title>
    <script src="https://cdn.jsdelivr.net/npm/chart.js"></script>
    <style>
        * { box-sizing: border-box; margin: 0; padding: 0; }
        body {
            font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
            background: #1a1a2e;
            color: #eee;
            padding: 20px;
        }
        .header {
            display: flex;
            justify-content: space-between;
            align-items: center;
            margin-bottom: 20px;
            padding-bottom: 20px;
            border-bottom: 1px solid #333;
        }
        h1 { font-size: 1.5rem; }
        .status { font-size: 0.9rem; color: #888; }
        button {
            background: #4361ee;
            color: white;
            border: none;
            padding: 10px 20px;
            border-radius: 5px;
            cursor: pointer;
            font-size: 1rem;
        }
        button:hover { background: #3a56d4; }
        button:disabled { background: #555; cursor: not-allowed; }
        .grid {
            display: grid;
            grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
            gap: 20px;
        }
        .card {
            background: #16213e;
            border-radius: 10px;
            padding: 20px;
        }
        .card h2 {
            font-size: 0.9rem;
            color: #888;
            margin-bottom: 10px;
            text-transform: uppercase;
        }
        .speed-display {
            font-size: 3rem;
            font-weight: bold;
            color: #4361ee;
        }
        .speed-unit { font-size: 1.5rem; color: #888; }
        .stat-row {
            display: flex;
            justify-content: space-between;
            padding: 10px 0;
            border-bottom: 1px solid #333;
        }
        .stat-row:last-child { border-bottom: none; }
        .stat-label { color: #888; }
        .stat-value { font-weight: bold; }
        .chart-container {
            position: relative;
            height: 300px;
            margin-top: 20px;
        }
        .full-width { grid-column: 1 / -1; }
        .indicator {
            display: inline-block;
            width: 10px;
            height: 10px;
            border-radius: 50%;
            margin-right: 5px;
        }
        .indicator.green { background: #4ade80; }
        .indicator.yellow { background: #fbbf24; }
        .indicator.red { background: #f87171; }
    </style>
</head>
<body>
    <div class="header">
        <div>
            <h1>Bandwidth Monitor</h1>
            <div class="status">
                Last test: <span id="lastTest">-</span> |
                Next test: <span id="nextTest">-</span>
            </div>
        </div>
        <button id="runTest" onclick="triggerTest()">Run Test Now</button>
    </div>

    <div class="grid">
        <div class="card">
            <h2>Current Speed</h2>
            <div>
                <span class="indicator" id="speedIndicator"></span>
                <span class="speed-display" id="currentSpeed">-</span>
                <span class="speed-unit">Mbps</span>
            </div>
        </div>

        <div class="card">
            <h2>Statistics</h2>
            <div class="stat-row">
                <span class="stat-label">Average</span>
                <span class="stat-value" id="avgSpeed">-</span>
            </div>
            <div class="stat-row">
                <span class="stat-label">Minimum</span>
                <span class="stat-value" id="minSpeed">-</span>
            </div>
            <div class="stat-row">
                <span class="stat-label">Maximum</span>
                <span class="stat-value" id="maxSpeed">-</span>
            </div>
            <div class="stat-row">
                <span class="stat-label">Uptime</span>
                <span class="stat-value" id="uptime">-</span>
            </div>
        </div>

        <div class="card full-width">
            <h2>Speed Over Time</h2>
            <div>
                <button onclick="setTimeRange('24h')" class="time-btn">24h</button>
                <button onclick="setTimeRange('7d')" class="time-btn">7d</button>
                <button onclick="setTimeRange('30d')" class="time-btn">30d</button>
                <button onclick="setTimeRange('all')" class="time-btn">All</button>
            </div>
            <div class="chart-container">
                <canvas id="speedChart"></canvas>
            </div>
        </div>
    </div>

    <script>
        let chart;
        let timeRange = '24h';

        async function fetchResults() {
            const response = await fetch('/api/results?limit=1000');
            return response.json();
        }

        async function fetchStats() {
            const response = await fetch('/api/stats');
            return response.json();
        }

        async function triggerTest() {
            const btn = document.getElementById('runTest');
            btn.disabled = true;
            btn.textContent = 'Running...';

            await fetch('/api/test', { method: 'POST' });

            setTimeout(() => {
                btn.disabled = false;
                btn.textContent = 'Run Test Now';
                refresh();
            }, 30000);
        }

        function setTimeRange(range) {
            timeRange = range;
            refresh();
        }

        function filterByTimeRange(results) {
            if (timeRange === 'all') return results;

            const now = new Date();
            const cutoff = new Date();

            switch(timeRange) {
                case '24h': cutoff.setHours(now.getHours() - 24); break;
                case '7d': cutoff.setDate(now.getDate() - 7); break;
                case '30d': cutoff.setDate(now.getDate() - 30); break;
            }

            return results.filter(r => new Date(r.timestamp) > cutoff);
        }

        function getSpeedIndicator(speed, advertised) {
            if (!advertised) advertised = 100;
            const ratio = speed / advertised;
            if (ratio >= 0.8) return 'green';
            if (ratio >= 0.5) return 'yellow';
            return 'red';
        }

        async function refresh() {
            const [results, stats] = await Promise.all([fetchResults(), fetchStats()]);

            // Update current speed
            if (results.length > 0 && results[0].download_mbps) {
                const speed = results[0].download_mbps.toFixed(1);
                document.getElementById('currentSpeed').textContent = speed;
                document.getElementById('speedIndicator').className =
                    'indicator ' + getSpeedIndicator(results[0].download_mbps);
                document.getElementById('lastTest').textContent =
                    new Date(results[0].timestamp).toLocaleString();
            }

            // Update stats
            document.getElementById('avgSpeed').textContent = stats.avg_download_mbps.toFixed(1) + ' Mbps';
            document.getElementById('minSpeed').textContent = stats.min_download_mbps.toFixed(1) + ' Mbps';
            document.getElementById('maxSpeed').textContent = stats.max_download_mbps.toFixed(1) + ' Mbps';

            const uptime = stats.total_tests > 0
                ? ((stats.successful_tests / stats.total_tests) * 100).toFixed(1)
                : 0;
            document.getElementById('uptime').textContent = uptime + '%';

            // Update chart
            const filtered = filterByTimeRange(results).reverse();
            const labels = filtered.map(r => new Date(r.timestamp).toLocaleString());
            const data = filtered.map(r => r.download_mbps || null);

            if (chart) {
                chart.data.labels = labels;
                chart.data.datasets[0].data = data;
                chart.update();
            } else {
                const ctx = document.getElementById('speedChart').getContext('2d');
                chart = new Chart(ctx, {
                    type: 'line',
                    data: {
                        labels: labels,
                        datasets: [{
                            label: 'Download Speed (Mbps)',
                            data: data,
                            borderColor: '#4361ee',
                            backgroundColor: 'rgba(67, 97, 238, 0.1)',
                            fill: true,
                            tension: 0.3
                        }]
                    },
                    options: {
                        responsive: true,
                        maintainAspectRatio: false,
                        scales: {
                            y: { beginAtZero: true }
                        }
                    }
                });
            }
        }

        // Initial load and auto-refresh
        refresh();
        setInterval(refresh, 60000);
    </script>
</body>
</html>
```

**Step 2: Update server.go to serve the template**

Add to imports in `web/server.go`:
```go
import (
	"embed"
	// ... existing imports
)

//go:embed templates/*
var templates embed.FS
```

Update `handleDashboard`:
```go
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
```

**Step 3: Commit**

```bash
git add web/
git commit -m "feat: add dashboard HTML template with charts"
```

---

### Task 10: Wire Everything Together in main.go

**Files:**
- Modify: `main.go`

**Step 1: Update main.go**

```go
package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/obrienk/bandwidth-monitor/config"
	"github.com/obrienk/bandwidth-monitor/scheduler"
	"github.com/obrienk/bandwidth-monitor/speedtest"
	"github.com/obrienk/bandwidth-monitor/storage"
	"github.com/obrienk/bandwidth-monitor/web"
)

func main() {
	cfg := config.Load()

	log.Printf("Bandwidth Monitor starting...")
	log.Printf("Config: interval=%s, db=%s, port=%d", cfg.TestInterval, cfg.DBPath, cfg.Port)

	// Initialize storage
	db, err := storage.NewDB(cfg.DBPath)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	// Create test runner function
	runTest := func() {
		log.Println("Running speed test...")
		result, err := speedtest.Run(60 * time.Second)
		if err != nil {
			log.Printf("Speed test error: %v", err)
			return
		}

		storageResult := &storage.SpeedTestResult{
			DownloadMbps: result.DownloadMbps,
			Error:        result.Error,
		}

		if err := db.Insert(storageResult); err != nil {
			log.Printf("Failed to store result: %v", err)
			return
		}

		if result.DownloadMbps != nil {
			log.Printf("Speed test complete: %.2f Mbps", *result.DownloadMbps)
		} else if result.Error != nil {
			log.Printf("Speed test failed: %s", *result.Error)
		}
	}

	// Initialize scheduler
	sched := scheduler.New(cfg.TestInterval, runTest)
	sched.Start()
	defer sched.Stop()

	// Run test on startup if configured
	if cfg.RunOnStartup {
		go runTest()
	}

	// Create web store adapter
	webStore := &webStoreAdapter{db: db}

	// Initialize and start web server
	server := web.NewServer(webStore, sched.TriggerNow, cfg.Port)

	// Handle shutdown gracefully
	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		log.Println("Shutting down...")
		sched.Stop()
		db.Close()
		os.Exit(0)
	}()

	log.Printf("Web server listening on http://0.0.0.0:%d", cfg.Port)
	if err := server.Start(); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}

// Adapter to convert storage types to web types
type webStoreAdapter struct {
	db *storage.DB
}

func (a *webStoreAdapter) GetResults(limit, offset int) ([]web.Result, error) {
	results, err := a.db.GetResults(limit, offset)
	if err != nil {
		return nil, err
	}

	webResults := make([]web.Result, len(results))
	for i, r := range results {
		webResults[i] = web.Result{
			ID:           r.ID,
			Timestamp:    r.Timestamp.Format(time.RFC3339),
			DownloadMbps: r.DownloadMbps,
			UploadMbps:   r.UploadMbps,
			LatencyMs:    r.LatencyMs,
			Error:        r.Error,
		}
	}
	return webResults, nil
}

func (a *webStoreAdapter) GetStats() (*web.Stats, error) {
	stats, err := a.db.GetStats()
	if err != nil {
		return nil, err
	}

	return &web.Stats{
		TotalTests:      stats.TotalTests,
		SuccessfulTests: stats.SuccessfulTests,
		AvgDownloadMbps: stats.AvgDownloadMbps,
		MinDownloadMbps: stats.MinDownloadMbps,
		MaxDownloadMbps: stats.MaxDownloadMbps,
		AvgUploadMbps:   stats.AvgUploadMbps,
		AvgLatencyMs:    stats.AvgLatencyMs,
	}, nil
}
```

Add missing import:
```go
import (
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
	// ... rest
)
```

**Step 2: Build and verify**

Run: `go build -o bandwidth-monitor .`
Expected: Binary builds without errors

**Step 3: Commit**

```bash
git add main.go
git commit -m "feat: wire up all components in main.go"
```

---

### Task 11: Systemd Service File

**Files:**
- Create: `bandwidth-monitor.service`

**Step 1: Create the service file**

```ini
[Unit]
Description=Bandwidth Monitor
After=network.target

[Service]
Type=simple
User=pi
WorkingDirectory=/home/pi
ExecStart=/home/pi/bandwidth-monitor
Restart=on-failure
RestartSec=10
Environment=DB_PATH=/home/pi/bandwidth.db
Environment=PORT=8080
Environment=TEST_INTERVAL=1h

[Install]
WantedBy=multi-user.target
```

**Step 2: Commit**

```bash
git add bandwidth-monitor.service
git commit -m "feat: add systemd service file"
```

---

### Task 12: Example Config and README

**Files:**
- Create: `config.example.yaml`
- Create: `README.md`

**Step 1: Create example config**

```yaml
# Bandwidth Monitor Configuration
# Copy to config.yaml and modify as needed

# How often to run speed tests (Go duration format)
test_interval: 1h

# Database file path
db_path: ./bandwidth.db

# Web server port
port: 8080

# Run a test immediately on startup
run_on_startup: true

# Your advertised ISP speed (for comparison display)
advertised_speed_mbps: 100
```

**Step 2: Create README**

```markdown
# Bandwidth Monitor

A lightweight broadband speed monitoring application for Raspberry Pi.

## Features

- Automated speed tests using fast.com (Netflix)
- Historical data storage in SQLite
- Web dashboard with charts and statistics
- Configurable test intervals

## Requirements

- Raspberry Pi (or any Linux system)
- Node.js with `fast-cli` installed: `npm install -g fast-cli`

## Installation

### Build from source

```bash
# On your development machine (cross-compile for Pi)
GOOS=linux GOARCH=arm64 go build -o bandwidth-monitor .

# Copy to Pi
scp bandwidth-monitor pi@raspberrypi:~/
```

### Install fast-cli on Pi

```bash
sudo apt update
sudo apt install nodejs npm
sudo npm install -g fast-cli
```

### Configure

Set environment variables or create config.yaml:

| Variable | Default | Description |
|----------|---------|-------------|
| TEST_INTERVAL | 1h | How often to run tests |
| DB_PATH | ./bandwidth.db | SQLite database path |
| PORT | 8080 | Web server port |
| RUN_ON_STARTUP | true | Run test immediately on start |
| ADVERTISED_SPEED_MBPS | - | Your ISP's advertised speed |

### Run as systemd service

```bash
sudo cp bandwidth-monitor.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable bandwidth-monitor
sudo systemctl start bandwidth-monitor
```

## Usage

Access the dashboard at `http://<pi-ip>:8080`

### API Endpoints

- `GET /api/results` - Get test results (supports `?limit=N&offset=M`)
- `GET /api/stats` - Get aggregated statistics
- `POST /api/test` - Trigger an immediate speed test
- `GET /health` - Health check

## License

MIT
```

**Step 3: Commit**

```bash
git add config.example.yaml README.md
git commit -m "docs: add README and example config"
```

---

## Summary

Total tasks: 12
Estimated commits: 12

The implementation follows this order:
1. Project setup
2. Configuration module
3. Storage module (schema, CRUD, stats)
4. Speed test module
5. Scheduler module
6. Web server (API)
7. Dashboard (HTML/JS)
8. Main entry point
9. Deployment files (systemd, config, README)

Each task uses TDD where applicable and results in a working commit.
