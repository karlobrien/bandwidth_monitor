package storage

import (
	"path/filepath"
	"testing"
	"time"
)

func TestNewDB(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")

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

func TestInsertAndGetResults(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")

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
	results, err := db.GetResults(time.Time{}, 10, 0)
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

func TestGetStats(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")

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

func floatPtr(f float64) *float64 { return &f }
func stringPtr(s string) *string  { return &s }

func TestConnectionPragmas(t *testing.T) {
	db, err := NewDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("failed to create db: %v", err)
	}
	defer db.Close()

	var mode string
	var timeout int
	if err := db.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if err := db.db.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" || timeout != 5000 {
		t.Errorf("expected wal/5000, got %s/%d", mode, timeout)
	}
}

func TestGetResultsSince(t *testing.T) {
	db, err := NewDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("failed to create db: %v", err)
	}
	defer db.Close()

	_, err = db.db.Exec(`INSERT INTO speed_tests (timestamp, download_mbps) VALUES
		(datetime('now', '-2 days'), 1), (datetime('now', '-1 hour'), 2)`)
	if err != nil {
		t.Fatal(err)
	}

	results, err := db.GetResults(time.Now().Add(-24*time.Hour), 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || *results[0].DownloadMbps != 2 {
		t.Errorf("expected only the recent result, got %d", len(results))
	}
}
