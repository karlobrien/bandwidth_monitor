package config

import (
	"os"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	// Clear any env vars
	os.Unsetenv("TEST_INTERVAL")
	os.Unsetenv("DB_PATH")
	os.Unsetenv("PORT")

	cfg := Load()

	if cfg.TestInterval != time.Hour {
		t.Errorf("expected TestInterval 1h, got %v", cfg.TestInterval)
	}
	if cfg.DBPath != "./bandwidth.db" {
		t.Errorf("expected DBPath ./bandwidth.db, got %s", cfg.DBPath)
	}
	if cfg.Port != 8080 {
		t.Errorf("expected Port 8080, got %d", cfg.Port)
	}
	if cfg.RunOnStartup != true {
		t.Errorf("expected RunOnStartup true, got %v", cfg.RunOnStartup)
	}
}

func TestLoadFromEnv(t *testing.T) {
	os.Setenv("TEST_INTERVAL", "30m")
	os.Setenv("DB_PATH", "/data/test.db")
	os.Setenv("PORT", "9090")
	os.Setenv("RUN_ON_STARTUP", "false")
	os.Setenv("ADVERTISED_SPEED_MBPS", "100")
	defer func() {
		os.Unsetenv("TEST_INTERVAL")
		os.Unsetenv("DB_PATH")
		os.Unsetenv("PORT")
		os.Unsetenv("RUN_ON_STARTUP")
		os.Unsetenv("ADVERTISED_SPEED_MBPS")
	}()

	cfg := Load()

	if cfg.TestInterval != 30*time.Minute {
		t.Errorf("expected TestInterval 30m, got %v", cfg.TestInterval)
	}
	if cfg.DBPath != "/data/test.db" {
		t.Errorf("expected DBPath /data/test.db, got %s", cfg.DBPath)
	}
	if cfg.Port != 9090 {
		t.Errorf("expected Port 9090, got %d", cfg.Port)
	}
	if cfg.RunOnStartup != false {
		t.Errorf("expected RunOnStartup false, got %v", cfg.RunOnStartup)
	}
	if cfg.AdvertisedSpeedMbps != 100.0 {
		t.Errorf("expected AdvertisedSpeedMbps 100, got %f", cfg.AdvertisedSpeedMbps)
	}
}
