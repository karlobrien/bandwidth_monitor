package speedtest

import (
	"testing"
	"time"
)

func TestRunSpeedTest(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	result, err := Run(60 * time.Second)
	if err != nil {
		t.Fatalf("speed test failed: %v", err)
	}

	if result.DownloadMbps == nil {
		t.Error("expected download speed")
	}

	if *result.DownloadMbps <= 0 {
		t.Errorf("expected positive download speed, got %f", *result.DownloadMbps)
	}

	t.Logf("Download: %.2f Mbps", *result.DownloadMbps)
}

func TestParseOutput(t *testing.T) {
	tests := []struct {
		name     string
		output   string
		expected float64
		hasError bool
	}{
		{
			name:     "simple output",
			output:   "92.5 Mbps",
			expected: 92.5,
		},
		{
			name:     "with extra text",
			output:   "Speed: 150.25 Mbps download",
			expected: 150.25,
		},
		{
			name:     "no match",
			output:   "error connecting",
			hasError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			speed, err := parseSpeed(tc.output)
			if tc.hasError {
				if err == nil {
					t.Error("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if speed != tc.expected {
				t.Errorf("expected %f, got %f", tc.expected, speed)
			}
		})
	}
}
