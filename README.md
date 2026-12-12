# Bandwidth Monitor

A self-hosted bandwidth monitoring application that periodically runs speed tests and displays results on a web dashboard. Built in Go with no external runtime dependencies.

## Features

- Automatic speed tests at configurable intervals
- Measures download speed, upload speed, and latency
- Web dashboard with interactive charts
- Historical data stored in SQLite
- REST API for programmatic access
- Single binary deployment
- Cross-platform (Linux, macOS, Windows, ARM64)

## Screenshot

The dashboard displays current speed, historical statistics, and a time-series chart of your connection performance.

## Quick Start

### Build from source

```bash
git clone https://github.com/karlobrien/bandwidth_monitor.git
cd bandwidth_monitor
go build -o bandwidth-monitor .
./bandwidth-monitor
```

Open http://localhost:8080 in your browser.

### Cross-compile for Raspberry Pi

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o bandwidth-monitor-arm64 .
```

## Configuration

Configuration is done via environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `8080` | Web server port |
| `BIND_ADDR` | (all interfaces) | Address to listen on; `127.0.0.1` restricts to this machine. The API has no authentication |
| `TEST_INTERVAL` | `1h` | Time between speed tests (e.g., `30m`, `2h`) |
| `DB_PATH` | `./bandwidth.db` | SQLite database file path |
| `RUN_ON_STARTUP` | `true` | Run a speed test immediately on startup |
| `ADVERTISED_SPEED_MBPS` | - | Your expected download speed. The dashboard shows green from 80% of it and yellow from 50% (without it: 50 and 25 Mbps) |

Invalid values stop the application at startup. `TEST_INTERVAL` must be at least `1m`.

Example:
```bash
TEST_INTERVAL=30m PORT=3000 ./bandwidth-monitor
```

## API Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/` | GET | Web dashboard |
| `/health` | GET | Health check (returns `ok`) |
| `/api/results` | GET | Speed test results (JSON) |
| `/api/stats` | GET | Aggregate statistics (JSON), all-time or for a range |
| `/api/history` | GET | Averaged slices of time for charting, plus the newest failed tests (JSON) |
| `/api/config` | GET | Test interval and advertised speed the dashboard uses (JSON) |
| `/api/test` | POST | Queue an immediate speed test (at most one a minute; cross-origin browser requests are refused) |

### Query Parameters

**GET /api/results**
- `limit` - Number of results to return (default: 100, maximum: 10000)
- `since` - Only results at or after this RFC 3339 time, e.g. `2026-01-02T03:04:05Z`
- `offset` - Pagination offset (default: 0)

**GET /api/stats**
- `since` - Only count tests at or after this RFC 3339 time. Without it, all tests are counted. The response includes when the minimum and maximum download happened.

**GET /api/history**
- `since` - Only include tests at or after this RFC 3339 time
- `bucket` - Slice length in seconds, from 60 to 2678400 (default: 3600). Each slice averages its successful tests and counts its failures. The response also lists up to 20 recent failed tests.

### Example API Usage

```bash
# Get recent results
curl http://localhost:8080/api/results?limit=10

# Get statistics
curl http://localhost:8080/api/stats

# Trigger a speed test
curl -X POST http://localhost:8080/api/test
```

## Deployment

### Security

The dashboard and API have no authentication, so only expose them to networks you trust. If you put them behind a reverse proxy, keep the original `Host` header (nginx: `proxy_set_header Host $http_host;`), or "Run Test Now" is refused.

Stopping the application during a speed test can take around 15 seconds.

### Raspberry Pi with systemd

1. Copy the binary to your Pi:
```bash
scp bandwidth-monitor-arm64 user@pi:~/bandwidth-monitor/bandwidth-monitor
```

2. Copy the service file:
```bash
scp bandwidth-monitor.service user@pi:~/
```

Before copying it, change `User=` and the `/home/obrienk` paths (`WorkingDirectory=` and `ExecStart=`) in the service file to match your Pi.

The service listens on all interfaces (set `BIND_ADDR=127.0.0.1` in the service file to restrict it to the Pi itself) and stores its database in `/var/lib/bandwidth-monitor/`, which systemd creates and is the only directory it can write to. Upgrading an older install? Follow [Upgrading an existing systemd install](#upgrading-an-existing-systemd-install) instead of these steps.

3. On the Pi, install and enable the service:
```bash
chmod +x ~/bandwidth-monitor/bandwidth-monitor
sudo mv ~/bandwidth-monitor.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable bandwidth-monitor
sudo systemctl start bandwidth-monitor
```

4. Check status:
```bash
sudo systemctl status bandwidth-monitor
journalctl -u bandwidth-monitor -f
```

### Upgrading an existing systemd install

The service file changed a lot since the first version (it used to have no sandboxing, listened on all interfaces and kept the database next to the binary). Replacing the binary alone is not enough. Do all of these, in order, on the Pi:

1. **Note your current settings.** Run `systemctl cat bandwidth-monitor` and write down any values you changed (`User=`, paths, `PORT`, `TEST_INTERVAL`, and so on). Copying the new service file over yours discards them.
2. **Stop the service** so the binary and database are not in use: `sudo systemctl stop bandwidth-monitor`.
3. **Copy the new binary and service file** (the `scp` commands in steps 1 and 2 of the install above, then `chmod +x` the binary), and re-apply the settings you noted in upgrade step 1 to the new service file. Add `Environment=ADVERTISED_SPEED_MBPS=<your plan speed>` if you want the dashboard colour thresholds based on it.
4. **Check who can reach the dashboard.** The service file listens on all interfaces (`BIND_ADDR=` is empty), so the dashboard works from other machines. The API has no authentication, so only run it on a network you trust, or set `BIND_ADDR=127.0.0.1` and use a reverse proxy (keep the `Host` header, see Security).
5. **Move the database** to its new location (the schema has not changed, so existing data works as it is):
   ```bash
   sudo mkdir -p /var/lib/bandwidth-monitor
   sudo cp <old DB_PATH directory>/bandwidth.db* /var/lib/bandwidth-monitor/   # e.g. ~/bandwidth-monitor/
   sudo chown -R <User=value>: /var/lib/bandwidth-monitor
   ```
   Keep the originals as a backup until you have checked the dashboard. If you skip this, the service starts with an empty database.
6. **Reload and start:**
   ```bash
   sudo mv ~/bandwidth-monitor.service /etc/systemd/system/
   sudo systemctl daemon-reload
   sudo systemctl start bandwidth-monitor
   ```
7. **Check it:** `systemctl status bandwidth-monitor`, `journalctl -u bandwidth-monitor -n 50`, then `curl http://127.0.0.1:<PORT>/health` on the Pi (should print `ok`) and open the dashboard to confirm your history is there.

### Docker (optional)

```dockerfile
FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY . .
RUN CGO_ENABLED=0 go build -o bandwidth-monitor .

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/bandwidth-monitor .
ENV DB_PATH=/data/bandwidth.db
VOLUME /data
EXPOSE 8080
CMD ["./bandwidth-monitor"]
```

Mount a named volume so history survives replacing the container:

```bash
docker build -t bandwidth-monitor .   # with the above saved as Dockerfile
docker run -d -p 8080:8080 -v bandwidth-data:/data --stop-timeout 30 bandwidth-monitor
```

## Architecture

```
bandwidth_monitor/
├── main.go              # Application entry point
├── config/              # Configuration loading
├── speedtest/           # Speed test execution (uses speedtest.net)
├── scheduler/           # Periodic test scheduling
├── storage/             # SQLite database operations
└── web/                 # HTTP server and dashboard
    ├── templates/       # HTML dashboard template
    └── static/          # Vendored Chart.js
```

## How It Works

1. On startup, the application initializes a SQLite database and starts a scheduler
2. The scheduler triggers speed tests at the configured interval
3. Each test selects the best server from 5 candidates based on latency
4. Results (download, upload, latency) are stored in the database
5. The web dashboard fetches and displays data via the REST API

## Tests

```bash
go test ./...                              # offline
SPEEDTEST_INTEGRATION=1 go test ./speedtest # runs a real speed test
```

## Tech Stack

- **Language:** Go
- **Database:** SQLite (pure-Go driver, no CGO)
- **Speed Test:** [speedtest-go](https://github.com/showwin/speedtest-go) library
- **Frontend:** Vanilla HTML/CSS/JavaScript with Chart.js

## License

MIT
