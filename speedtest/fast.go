package speedtest

import (
	"context"
	"log"
	"sort"
	"time"

	"github.com/showwin/speedtest-go/speedtest"
)

type Result struct {
	DownloadMbps *float64
	UploadMbps   *float64
	LatencyMs    *float64
	Error        *string
	ServerName   string
	ServerID     string
}

func Run(timeout time.Duration) (*Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Create speedtest client
	client := speedtest.New()

	// Fetch server list
	servers, err := client.FetchServerListContext(ctx)
	if err != nil {
		errStr := "failed to fetch servers: " + err.Error()
		return &Result{Error: &errStr}, nil
	}

	if len(servers) == 0 {
		errStr := "no servers available"
		return &Result{Error: &errStr}, nil
	}

	// Test latency on top 5 closest servers to find the best one
	testCount := 5
	if len(servers) < testCount {
		testCount = len(servers)
	}

	log.Printf("Testing latency on %d servers...", testCount)
	for i := 0; i < testCount; i++ {
		servers[i].PingTestContext(ctx, nil)
		log.Printf("  Server %s (%s): %v", servers[i].Name, servers[i].ID, servers[i].Latency)
	}

	// Sort tested servers by latency and pick the best
	testedServers := servers[:testCount]
	sort.Slice(testedServers, func(i, j int) bool {
		return testedServers[i].Latency < testedServers[j].Latency
	})

	server := testedServers[0]
	log.Printf("Selected server: %s (%s, %s) - Latency: %v",
		server.Name, server.Sponsor, server.ID, server.Latency)

	// Run download test
	log.Println("Running download test...")
	err = server.DownloadTestContext(ctx)
	if err != nil {
		errStr := "download test failed: " + err.Error()
		return &Result{Error: &errStr, ServerName: server.Name, ServerID: server.ID}, nil
	}
	log.Printf("Download: %.2f Mbps", server.DLSpeed.Mbps())

	// Run upload test
	log.Println("Running upload test...")
	err = server.UploadTestContext(ctx)
	if err != nil {
		errStr := "upload test failed: " + err.Error()
		return &Result{Error: &errStr, ServerName: server.Name, ServerID: server.ID}, nil
	}
	log.Printf("Upload: %.2f Mbps", server.ULSpeed.Mbps())

	// Validate results
	if !server.CheckResultValid() {
		log.Println("Warning: Speed test results may not be valid")
	}

	// Extract results
	downloadMbps := server.DLSpeed.Mbps()
	uploadMbps := server.ULSpeed.Mbps()
	latencyMs := float64(server.Latency.Milliseconds())

	// Sanity check - if download is less than 1 Mbps but upload is reasonable,
	// something might be wrong
	if downloadMbps < 1.0 && uploadMbps > 10.0 {
		log.Printf("Warning: Suspiciously low download (%.2f Mbps) vs upload (%.2f Mbps)",
			downloadMbps, uploadMbps)
	}

	return &Result{
		DownloadMbps: &downloadMbps,
		UploadMbps:   &uploadMbps,
		LatencyMs:    &latencyMs,
		ServerName:   server.Name,
		ServerID:     server.ID,
	}, nil
}
