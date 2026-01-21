package speedtest

import (
	"context"
	"time"

	"github.com/showwin/speedtest-go/speedtest"
)

type Result struct {
	DownloadMbps *float64
	UploadMbps   *float64
	LatencyMs    *float64
	Error        *string
}

func Run(timeout time.Duration) (*Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Fetch server list
	servers, err := speedtest.FetchServerListContext(ctx)
	if err != nil {
		errStr := "failed to fetch servers: " + err.Error()
		return &Result{Error: &errStr}, nil
	}

	if len(servers) == 0 {
		errStr := "no servers available"
		return &Result{Error: &errStr}, nil
	}

	// Use the first (closest) server
	server := servers[0]

	// Run ping test
	err = server.PingTestContext(ctx, nil)
	if err != nil {
		errStr := "ping test failed: " + err.Error()
		return &Result{Error: &errStr}, nil
	}

	// Run download test
	err = server.DownloadTestContext(ctx)
	if err != nil {
		errStr := "download test failed: " + err.Error()
		return &Result{Error: &errStr}, nil
	}

	// Run upload test
	err = server.UploadTestContext(ctx)
	if err != nil {
		errStr := "upload test failed: " + err.Error()
		return &Result{Error: &errStr}, nil
	}

	// Extract results (ByteRate.Mbps() converts to megabits per second)
	downloadMbps := server.DLSpeed.Mbps()
	uploadMbps := server.ULSpeed.Mbps()
	latencyMs := float64(server.Latency.Milliseconds())

	return &Result{
		DownloadMbps: &downloadMbps,
		UploadMbps:   &uploadMbps,
		LatencyMs:    &latencyMs,
	}, nil
}
