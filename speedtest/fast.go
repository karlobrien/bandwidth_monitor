package speedtest

import (
	"context"
	"errors"
	"log"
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

// pickServer pings each candidate and returns the reachable one with the lowest
// latency. The library marks a failed ping with a latency of -1, so those must be
// discarded rather than sorted.
func pickServer(ctx context.Context, candidates []*speedtest.Server, ping func(context.Context, *speedtest.Server) error) (*speedtest.Server, error) {
	var best *speedtest.Server
	for _, s := range candidates {
		if err := ping(ctx, s); err != nil {
			log.Printf("  Server %s (%s): ping failed: %v", s.Name, s.ID, err)
			continue
		}
		log.Printf("  Server %s (%s): %v", s.Name, s.ID, s.Latency)
		if s.Latency > 0 && (best == nil || s.Latency < best.Latency) {
			best = s
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if best == nil {
		return nil, errors.New("no reachable servers")
	}
	return best, nil
}

// checkPhase reports whether a download or upload phase produced a usable
// measurement. The library returns a nil error even when every request fails or
// the context expires, so the context and the rate have to be checked too.
func checkPhase(ctx context.Context, err error, rate speedtest.ByteRate) error {
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if rate <= 0 {
		return errors.New("no data transferred")
	}
	return nil
}

func Run(parent context.Context, timeout time.Duration) (*Result, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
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
	server, err := pickServer(ctx, servers[:testCount], func(ctx context.Context, s *speedtest.Server) error {
		return s.PingTestContext(ctx, nil)
	})
	if err != nil {
		errStr := err.Error()
		return &Result{Error: &errStr}, nil
	}

	log.Printf("Selected server: %s (%s, %s) - Latency: %v",
		server.Name, server.Sponsor, server.ID, server.Latency)

	// Run download test
	log.Println("Running download test...")
	err = server.DownloadTestContext(ctx)
	if err = checkPhase(ctx, err, server.DLSpeed); err != nil {
		errStr := "download test failed: " + err.Error()
		return &Result{Error: &errStr, ServerName: server.Name, ServerID: server.ID}, nil
	}
	log.Printf("Download: %.2f Mbps", server.DLSpeed.Mbps())

	// Run upload test
	log.Println("Running upload test...")
	err = server.UploadTestContext(ctx)
	if err = checkPhase(ctx, err, server.ULSpeed); err != nil {
		errStr := "upload test failed: " + err.Error()
		return &Result{Error: &errStr, ServerName: server.Name, ServerID: server.ID}, nil
	}
	log.Printf("Upload: %.2f Mbps", server.ULSpeed.Mbps())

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
