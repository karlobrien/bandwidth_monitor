# Bandwidth Monitor Design

A Raspberry Pi 5 application that monitors broadband speeds with historical tracking and a real-time web dashboard.

## Requirements

- **Historical tracking**: Log speeds over time to identify patterns and verify ISP performance
- **Real-time dashboard**: Web interface accessible from any device on the network
- **Configurable test interval**: Default hourly, user-adjustable
- **Speed test service**: Fast.com (Netflix)
- **Data retention**: Forever (user manages pruning)
- **Technology**: Go (single binary), SQLite storage

## Architecture

### Single Binary (Monolithic)

One Go process with three components:

1. **Scheduler** - Runs speed tests at configurable intervals using Go's ticker. Supports on-demand tests via API.

2. **Storage Layer** - SQLite database with schema:
   ```sql
   CREATE TABLE speed_tests (
       id INTEGER PRIMARY KEY AUTOINCREMENT,
       timestamp DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
       download_mbps REAL,
       upload_mbps REAL,
       latency_ms REAL,
       error TEXT
   );
   CREATE INDEX idx_timestamp ON speed_tests(timestamp);
   ```

3. **Web Server** - Dashboard and REST API:
   - `GET /` - Dashboard HTML
   - `GET /api/results` - JSON results with time range filters
   - `GET /api/stats` - Aggregated statistics
   - `POST /api/test` - Trigger immediate test
   - `GET /api/config` - Current configuration
   - `PUT /api/config` - Update test interval

### Configuration

Environment variables or `config.yaml`:
- `TEST_INTERVAL` (default: `1h`)
- `DB_PATH` (default: `./bandwidth.db`)
- `PORT` (default: `8080`)
- `RUN_ON_STARTUP` (default: `true`)
- `ADVERTISED_SPEED_MBPS` (optional, for comparison stats)

## Web Dashboard

### Layout

**Header Bar**
- App title, last test timestamp, next test countdown
- "Run Test Now" button

**Current Status Panel**
- Large download speed display
- Upload speed and latency (smaller)
- Color indicator based on configurable thresholds

**Charts Section**
- Timeline chart (24h / 7d / 30d / all time)
- Time-of-day heatmap showing speed patterns by hour
- Distribution histogram of speed frequencies

**Statistics Panel**
- Averages: daily, weekly, monthly, all-time
- Min/max speeds with timestamps
- Comparison to advertised ISP speed
- Uptime percentage (successful tests)

### Technology

- Server-rendered HTML with embedded JavaScript
- Chart.js or uPlot for visualization
- Auto-refresh every minute
- Mobile-responsive

## Error Handling & Reliability

### Test Failures
- Store with `download_mbps = NULL`, populate `error` column
- Dashboard shows gaps in timeline for failed tests
- Statistics include uptime percentage

### Graceful Degradation
- Continue running if DB write fails (log error)
- Serve cached data if DB temporarily locked
- 60-second test timeout

### Startup
- Auto-create database and tables
- Optional immediate test on startup
- Log configuration values

### Logging
- Structured logs with timestamps to stdout
- Levels: info, warn, error
- Systemd captures to journal

## Project Structure

```
bandwidth_monitor/
├── main.go                 # Entry point
├── config/
│   └── config.go           # Configuration loading
├── speedtest/
│   └── fast.go             # Fast.com test execution
├── storage/
│   └── sqlite.go           # Database operations
├── scheduler/
│   └── scheduler.go        # Interval-based runner
├── web/
│   ├── server.go           # HTTP routes
│   ├── api.go              # JSON API endpoints
│   └── templates/
│       └── dashboard.html  # Dashboard template
├── static/
│   ├── style.css           # Styles
│   └── app.js              # Charts, auto-refresh
├── config.example.yaml
├── bandwidth-monitor.service  # Systemd unit
├── go.mod
├── go.sum
├── README.md
└── .gitignore
```

## Dependencies

- `github.com/mattn/go-sqlite3` - SQLite driver
- Fast.com integration (Go native or shell out)
- Standard library for HTTP, JSON, templates

## Build & Deploy

```bash
# Local build
go build -o bandwidth-monitor .

# Cross-compile for Raspberry Pi 5 (ARM64)
GOOS=linux GOARCH=arm64 go build -o bandwidth-monitor .

# Deploy
scp bandwidth-monitor pi@raspberrypi:~/
scp config.yaml pi@raspberrypi:~/

# On Pi: install and enable service
sudo cp bandwidth-monitor.service /etc/systemd/system/
sudo systemctl enable bandwidth-monitor
sudo systemctl start bandwidth-monitor
```

## Access

Once running: `http://<pi-ip>:8080`
