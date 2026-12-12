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
	// MinDownloadAt and MaxDownloadAt are zero when there are no successful tests.
	MinDownloadAt time.Time
	MaxDownloadAt time.Time
}

// usable matches a test that produced real measurements. Older versions stored
// failed measurements as successes with a zero or negative speed, so the speed
// is checked as well as the error.
// COALESCE keeps a row with a NULL speed from making the whole test NULL,
// which would drop it from both the successes and the failures.
const usable = `COALESCE(error IS NULL AND download_mbps > 0 AND (upload_mbps IS NULL OR upload_mbps > 0), 0)`

// sinceText matches the text format written by CURRENT_TIMESTAMP. A zero since
// sorts before every stored value.
func sinceText(since time.Time) string {
	return since.UTC().Format(time.DateTime)
}

// GetStats summarises the tests at or after since. A zero since covers all of them.
func (d *DB) GetStats(since time.Time) (*Stats, error) {
	var stats Stats
	from := sinceText(since)

	err := d.db.QueryRow(`
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN `+usable+` THEN 1 ELSE 0 END), 0),
			COALESCE(AVG(CASE WHEN `+usable+` THEN download_mbps END), 0),
			COALESCE(MIN(CASE WHEN `+usable+` THEN download_mbps END), 0),
			COALESCE(MAX(CASE WHEN `+usable+` THEN download_mbps END), 0),
			COALESCE(AVG(CASE WHEN `+usable+` THEN upload_mbps END), 0),
			COALESCE(AVG(CASE WHEN `+usable+` THEN latency_ms END), 0)
		FROM speed_tests WHERE timestamp >= ?`, from,
	).Scan(
		&stats.TotalTests,
		&stats.SuccessfulTests,
		&stats.AvgDownloadMbps,
		&stats.MinDownloadMbps,
		&stats.MaxDownloadMbps,
		&stats.AvgUploadMbps,
		&stats.AvgLatencyMs,
	)
	if err != nil {
		return nil, err
	}
	if stats.SuccessfulTests == 0 {
		return &stats, nil
	}

	at := func(order string) (time.Time, error) {
		var t time.Time
		err := d.db.QueryRow(
			`SELECT timestamp FROM speed_tests WHERE `+usable+` AND timestamp >= ?
			 ORDER BY download_mbps `+order+`, id DESC LIMIT 1`, from,
		).Scan(&t)
		return t, err
	}
	if stats.MinDownloadAt, err = at("ASC"); err != nil {
		return nil, err
	}
	if stats.MaxDownloadAt, err = at("DESC"); err != nil {
		return nil, err
	}
	return &stats, nil
}

// Bucket averages the usable tests in one time slice. The speeds are nil when
// the slice held only failures.
type Bucket struct {
	Start        time.Time
	DownloadMbps *float64
	UploadMbps   *float64
	LatencyMs    *float64
	Tests        int
	Failed       int
}

// GetBuckets groups the tests at or after since into slices of the given
// length, oldest first, so a long history can be charted with a few points.
func (d *DB) GetBuckets(since time.Time, bucket time.Duration) ([]Bucket, error) {
	secs := int64(bucket / time.Second)
	if secs < 1 {
		secs = 1
	}
	rows, err := d.db.Query(`
		SELECT
			(CAST(strftime('%s', timestamp) AS INTEGER) / ?) * ? AS start,
			AVG(CASE WHEN `+usable+` THEN download_mbps END),
			AVG(CASE WHEN `+usable+` THEN upload_mbps END),
			AVG(CASE WHEN `+usable+` THEN latency_ms END),
			COUNT(*),
			SUM(CASE WHEN `+usable+` THEN 0 ELSE 1 END)
		FROM speed_tests WHERE timestamp >= ?
		GROUP BY start ORDER BY start`, secs, secs, sinceText(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	buckets := []Bucket{}
	for rows.Next() {
		var b Bucket
		var start int64
		if err := rows.Scan(&start, &b.DownloadMbps, &b.UploadMbps, &b.LatencyMs, &b.Tests, &b.Failed); err != nil {
			return nil, err
		}
		b.Start = time.Unix(start, 0).UTC()
		buckets = append(buckets, b)
	}
	return buckets, rows.Err()
}

// GetFailures returns the newest failed tests at or after since, newest first.
// A test with unusable speeds but no message reports a generic error.
func (d *DB) GetFailures(since time.Time, limit int) ([]SpeedTestResult, error) {
	rows, err := d.db.Query(
		`SELECT id, timestamp, COALESCE(error, 'invalid measurement')
		 FROM speed_tests WHERE NOT (`+usable+`) AND timestamp >= ?
		 ORDER BY timestamp DESC, id DESC LIMIT ?`, sinceText(since), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	failures := []SpeedTestResult{}
	for rows.Next() {
		var r SpeedTestResult
		var msg string
		if err := rows.Scan(&r.ID, &r.Timestamp, &msg); err != nil {
			return nil, err
		}
		r.Error = &msg
		failures = append(failures, r)
	}
	return failures, rows.Err()
}

// GetResults returns results newest first. A zero since returns all of them.
func (d *DB) GetResults(since time.Time, limit, offset int) ([]SpeedTestResult, error) {
	rows, err := d.db.Query(
		`SELECT id, timestamp, download_mbps, upload_mbps, latency_ms, error
		 FROM speed_tests WHERE timestamp >= ? ORDER BY timestamp DESC, id DESC LIMIT ? OFFSET ?`,
		sinceText(since), limit, offset,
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
