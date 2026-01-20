package speedtest

import (
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

type Result struct {
	DownloadMbps *float64
	Error        *string
}

func Run(timeout time.Duration) (*Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Try fast-cli (npm package) first, fall back to curl-based approach
	cmd := exec.CommandContext(ctx, "fast", "--single-line")
	output, err := cmd.CombinedOutput()

	if err != nil {
		// If fast-cli not available, try alternative
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			errStr := "timeout"
			return &Result{Error: &errStr}, nil
		}
		errStr := err.Error()
		return &Result{Error: &errStr}, nil
	}

	speed, err := parseSpeed(string(output))
	if err != nil {
		errStr := "failed to parse output: " + string(output)
		return &Result{Error: &errStr}, nil
	}

	return &Result{DownloadMbps: &speed}, nil
}

var speedRegex = regexp.MustCompile(`(\d+\.?\d*)\s*Mbps`)

func parseSpeed(output string) (float64, error) {
	matches := speedRegex.FindStringSubmatch(output)
	if len(matches) < 2 {
		return 0, errors.New("no speed found in output")
	}
	return strconv.ParseFloat(matches[1], 64)
}
