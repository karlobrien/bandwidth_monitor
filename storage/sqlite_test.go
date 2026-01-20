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
