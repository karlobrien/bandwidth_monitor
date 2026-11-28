package storage

import (
	"database/sql"
	"time"

	_ "modernc.org/sqlite"
)

type SpeedTestResult struct {
	ID           int64
	Timestamp    time.Time
	DownloadMbps *float64
	UploadMbps   *float64
	LatencyMs    *float64
	Error        *string
}

type DB struct {
	db *sql.DB
}

func NewDB(path string) (*DB, error) {
	// WAL lets the dashboard read while a result is being written, and the busy
	// timeout makes a blocked writer wait instead of failing.
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}

	if err := createSchema(db); err != nil {
		db.Close()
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

func (d *DB) Insert(result *SpeedTestResult) error {
	_, err := d.db.Exec(
		`INSERT INTO speed_tests (download_mbps, upload_mbps, latency_ms, error) VALUES (?, ?, ?, ?)`,
		result.DownloadMbps, result.UploadMbps, result.LatencyMs, result.Error,
	)
	return err
}

type Stats struct {
	TotalTests      int
	SuccessfulTests int
	AvgDownloadMbps float64
	MinDownloadMbps float64
	MaxDownloadMbps float64
	AvgUploadMbps   float64
	AvgLatencyMs    float64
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

// GetResults returns results newest first. A zero since returns all of them.
func (d *DB) GetResults(since time.Time, limit, offset int) ([]SpeedTestResult, error) {
	rows, err := d.db.Query(
		`SELECT id, timestamp, download_mbps, upload_mbps, latency_ms, error
		 FROM speed_tests WHERE timestamp >= ? ORDER BY timestamp DESC, id DESC LIMIT ? OFFSET ?`,
		// matches the text format written by CURRENT_TIMESTAMP
		since.UTC().Format(time.DateTime), limit, offset,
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
