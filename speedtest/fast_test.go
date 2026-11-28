package speedtest

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestRunSpeedTest(t *testing.T) {
	if os.Getenv("SPEEDTEST_INTEGRATION") == "" {
		t.Skip("set SPEEDTEST_INTEGRATION=1 to run a real speed test")
	}

	result, err := Run(context.Background(), 120*time.Second)
	if err != nil {
		t.Fatalf("speed test failed: %v", err)
	}

	if result.Error != nil {
		t.Fatalf("speed test returned error: %s", *result.Error)
	}

	if result.DownloadMbps == nil {
		t.Error("expected download speed")
	} else if *result.DownloadMbps <= 0 {
		t.Errorf("expected positive download speed, got %f", *result.DownloadMbps)
	}

	if result.UploadMbps == nil {
		t.Error("expected upload speed")
	} else if *result.UploadMbps <= 0 {
		t.Errorf("expected positive upload speed, got %f", *result.UploadMbps)
	}

	if result.LatencyMs == nil {
		t.Error("expected latency")
	} else if *result.LatencyMs <= 0 {
		t.Errorf("expected positive latency, got %f", *result.LatencyMs)
	}

	t.Logf("Download: %.2f Mbps, Upload: %.2f Mbps, Latency: %.0f ms",
		*result.DownloadMbps, *result.UploadMbps, *result.LatencyMs)
}
