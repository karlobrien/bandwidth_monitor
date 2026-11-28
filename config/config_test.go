package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	// Clear any env vars
	for _, k := range []string{"TEST_INTERVAL", "DB_PATH", "PORT", "RUN_ON_STARTUP", "ADVERTISED_SPEED_MBPS"} {
		t.Setenv(k, "") // empty is treated as unset
	}

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}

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
	t.Setenv("TEST_INTERVAL", "30m")
	t.Setenv("DB_PATH", "/data/test.db")
	t.Setenv("PORT", "9090")
	t.Setenv("BIND_ADDR", "127.0.0.1")
	t.Setenv("RUN_ON_STARTUP", "false")
	t.Setenv("ADVERTISED_SPEED_MBPS", "100")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.TestInterval != 30*time.Minute {
		t.Errorf("expected TestInterval 30m, got %v", cfg.TestInterval)
	}
	if cfg.DBPath != "/data/test.db" {
		t.Errorf("expected DBPath /data/test.db, got %s", cfg.DBPath)
	}
	if cfg.BindAddr != "127.0.0.1" {
		t.Errorf("expected BindAddr 127.0.0.1, got %s", cfg.BindAddr)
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

func TestLoadRejectsBadValues(t *testing.T) {
	cases := [][2]string{
		{"TEST_INTERVAL", "0"},
		{"TEST_INTERVAL", "-1h"},
		{"TEST_INTERVAL", "1s"},
		{"TEST_INTERVAL", "hourly"},
		{"PORT", "70000"},
		{"RUN_ON_STARTUP", "maybe"},
		{"ADVERTISED_SPEED_MBPS", "NaN"},
	}
	for _, c := range cases {
		t.Run(c[0]+"="+c[1], func(t *testing.T) {
			t.Setenv(c[0], c[1])
			if _, err := Load(); err == nil {
				t.Error("expected an error")
			}
		})
	}
}
