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

	stats, err := db.GetStats(time.Time{})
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

func seed(t *testing.T, db *DB) {
	t.Helper()
	_, err := db.db.Exec(`INSERT INTO speed_tests (timestamp, download_mbps, upload_mbps, latency_ms, error) VALUES
		(datetime('now', '-3 days'), 50, 10, 20, NULL),
		(datetime('now', '-3 hours'), 100, 40, 10, NULL),
		(datetime('now', '-2 hours'), 120, 44, 12, NULL),
		(datetime('now', '-90 minutes'), NULL, NULL, NULL, 'timeout'),
		(datetime('now', '-1 hour'), -0.000008, -0.000008, 0, NULL)`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetStatsSinceIgnoresUnusableTests(t *testing.T) {
	db, err := NewDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	seed(t, db)

	all, err := db.GetStats(time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if all.TotalTests != 5 || all.SuccessfulTests != 3 || all.MinDownloadMbps != 50 || all.MaxDownloadMbps != 120 {
		t.Errorf("all-time stats wrong: %+v", all)
	}

	day, err := db.GetStats(time.Now().Add(-24 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if day.TotalTests != 4 || day.SuccessfulTests != 2 || day.AvgDownloadMbps != 110 || day.MinDownloadMbps != 100 {
		t.Errorf("24h stats wrong: %+v", day)
	}
	if day.MinDownloadAt.IsZero() || day.MaxDownloadAt.IsZero() || !day.MaxDownloadAt.After(day.MinDownloadAt) {
		t.Errorf("min/max times wrong: %v %v", day.MinDownloadAt, day.MaxDownloadAt)
	}

	none, err := db.GetStats(time.Now().Add(time.Hour))
	if err != nil || none.TotalTests != 0 || !none.MinDownloadAt.IsZero() {
		t.Errorf("empty range: %+v %v", none, err)
	}
}

func TestGetBucketsAndFailures(t *testing.T) {
	db, err := NewDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	seed(t, db)

	buckets, err := db.GetBuckets(time.Now().Add(-24*time.Hour), 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var tests, failed int
	for _, b := range buckets {
		tests += b.Tests
		failed += b.Failed
	}
	if tests != 4 || failed != 2 {
		t.Errorf("got %d tests, %d failed across %d buckets", tests, failed, len(buckets))
	}

	empty, err := db.GetBuckets(time.Now().Add(time.Hour), time.Hour)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("empty range should give an empty, non-nil slice: %v %v", empty, err)
	}

	failures, err := db.GetFailures(time.Time{}, 10)
	if err != nil || len(failures) != 2 {
		t.Fatalf("got %d failures, %v", len(failures), err)
	}
	if *failures[0].Error != "invalid measurement" || *failures[1].Error != "timeout" {
		t.Errorf("newest first with a generic message for unusable speeds: %q, %q", *failures[0].Error, *failures[1].Error)
	}
}

// A row with no error and no speeds is not a success, and must still be counted
// as a failure rather than vanishing from both.
func TestRowWithoutSpeedsIsAFailure(t *testing.T) {
	db, err := NewDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.db.Exec(`INSERT INTO speed_tests (download_mbps) VALUES (NULL)`); err != nil {
		t.Fatal(err)
	}

	stats, err := db.GetStats(time.Time{})
	if err != nil || stats.TotalTests != 1 || stats.SuccessfulTests != 0 {
		t.Errorf("stats: %+v %v", stats, err)
	}
	failures, err := db.GetFailures(time.Time{}, 10)
	if err != nil || len(failures) != 1 || *failures[0].Error != "invalid measurement" {
		t.Errorf("failures: %v %v", failures, err)
	}
}
