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
