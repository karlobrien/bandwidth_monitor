package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/obrienk/bandwidth-monitor/config"
	"github.com/obrienk/bandwidth-monitor/scheduler"
	"github.com/obrienk/bandwidth-monitor/speedtest"
	"github.com/obrienk/bandwidth-monitor/storage"
	"github.com/obrienk/bandwidth-monitor/web"
)

// storeAdapter adapts storage.DB to the web.Store interface
type storeAdapter struct {
	db              *storage.DB
	advertisedSpeed float64
}

func (a *storeAdapter) GetResults(since time.Time, limit, offset int) ([]web.Result, error) {
	results, err := a.db.GetResults(since, limit, offset)
	if err != nil {
		return nil, err
	}

	webResults := make([]web.Result, len(results))
	for i, r := range results {
		webResults[i] = web.Result{
			ID:           r.ID,
			Timestamp:    r.Timestamp.Format(time.RFC3339),
			DownloadMbps: r.DownloadMbps,
			UploadMbps:   r.UploadMbps,
			LatencyMs:    r.LatencyMs,
			Error:        r.Error,
		}
	}
	return webResults, nil
}

func (a *storeAdapter) GetStats(since time.Time) (*web.Stats, error) {
	stats, err := a.db.GetStats(since)
	if err != nil {
		return nil, err
	}

	return &web.Stats{
		TotalTests:      stats.TotalTests,
		SuccessfulTests: stats.SuccessfulTests,
		AvgDownloadMbps: stats.AvgDownloadMbps,
		MinDownloadMbps: stats.MinDownloadMbps,
		MaxDownloadMbps: stats.MaxDownloadMbps,
		AvgUploadMbps:   stats.AvgUploadMbps,
		AvgLatencyMs:    stats.AvgLatencyMs,
		MinDownloadAt:   formatTime(stats.MinDownloadAt),
		MaxDownloadAt:   formatTime(stats.MaxDownloadAt),

		AdvertisedSpeedMbps: a.advertisedSpeed,
	}, nil
}

// formatTime returns nil for the zero time, which JSON shows as null.
func formatTime(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.Format(time.RFC3339)
	return &s
}

func (a *storeAdapter) GetHistory(since time.Time, bucket time.Duration) (*web.History, error) {
	buckets, err := a.db.GetBuckets(since, bucket)
	if err != nil {
		return nil, err
	}
	failures, err := a.db.GetFailures(since, 20)
	if err != nil {
		return nil, err
	}

	h := &web.History{
		Buckets:  make([]web.Bucket, len(buckets)),
		Failures: make([]web.Failure, len(failures)),
	}
	for i, b := range buckets {
		h.Buckets[i] = web.Bucket{
			Start:        b.Start.Format(time.RFC3339),
			DownloadMbps: b.DownloadMbps,
			UploadMbps:   b.UploadMbps,
			LatencyMs:    b.LatencyMs,
			Tests:        b.Tests,
			Failed:       b.Failed,
		}
	}
	for i, f := range failures {
		h.Failures[i] = web.Failure{ID: f.ID, Timestamp: f.Timestamp.Format(time.RFC3339), Error: *f.Error}
	}
	return h, nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Println("Bandwidth Monitor starting...")

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	log.Printf("Config: interval=%s, port=%d, db=%s, run_on_startup=%v",
		cfg.TestInterval, cfg.Port, cfg.DBPath, cfg.RunOnStartup)

	// Initialize database
	db, err := storage.NewDB(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("failed to initialize database: %w", err)
	}
	defer db.Close()
	log.Println("Database initialized")

	// Create speed test runner function
	runSpeedTest := func(ctx context.Context) {
		log.Println("Running speed test...")
		result, err := speedtest.Run(ctx, 60*time.Second)
		// A test interrupted by shutdown says nothing about the connection.
		if ctx.Err() != nil {
			log.Println("Speed test cancelled")
			return
		}
		if err != nil {
			log.Printf("Speed test error: %v", err)
			return
		}

		// Convert speedtest.Result to storage.SpeedTestResult
		dbResult := &storage.SpeedTestResult{
			DownloadMbps: result.DownloadMbps,
			UploadMbps:   result.UploadMbps,
			LatencyMs:    result.LatencyMs,
			Error:        result.Error,
		}

		if err := db.Insert(dbResult); err != nil {
			log.Printf("Failed to store result: %v", err)
			return
		}

		if result.DownloadMbps != nil {
			log.Printf("Speed test complete: Download=%.2f Mbps, Upload=%.2f Mbps, Latency=%.0f ms",
				*result.DownloadMbps, *result.UploadMbps, *result.LatencyMs)
		} else if result.Error != nil {
			log.Printf("Speed test failed: %s", *result.Error)
		}
	}

	// Create and start scheduler
	sched := scheduler.New(cfg.TestInterval, runSpeedTest)
	sched.Start()
	defer sched.Stop()
	log.Printf("Scheduler started (interval: %s)", cfg.TestInterval)

	// Run initial test if configured
	if cfg.RunOnStartup {
		log.Println("Queueing startup speed test...")
		sched.TriggerNow()
	}

	// Create web server
	adapter := &storeAdapter{db: db, advertisedSpeed: cfg.AdvertisedSpeedMbps}
	server := web.NewServer(adapter, sched.TriggerNow, net.JoinHostPort(cfg.BindAddr, strconv.Itoa(cfg.Port)))

	server.Info = web.Info{
		TestIntervalSeconds: int(cfg.TestInterval / time.Second),
		AdvertisedSpeedMbps: cfg.AdvertisedSpeedMbps,
	}

	// Setup graceful shutdown
	sigCtx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	// Start server in goroutine
	serverErr := make(chan error, 1)
	go func() {
		log.Printf("Web server starting on port %d", cfg.Port)
		serverErr <- server.Start()
	}()

	// Wait for shutdown signal or server error
	select {
	case <-sigCtx.Done():
		log.Println("Received signal, shutting down...")
	case err := <-serverErr:
		return fmt.Errorf("server error: %w", err)
	}
	stopSignals() // a second signal now kills the process

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("Server shutdown: %v", err)
	}
	sched.Stop() // cancels any running test before the database is closed

	log.Println("Shutdown complete")
	return nil
}
