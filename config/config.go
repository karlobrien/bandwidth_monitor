package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	TestInterval        time.Duration
	DBPath              string
	Port                int
	RunOnStartup        bool
	AdvertisedSpeedMbps float64
}

func Load() *Config {
	cfg := &Config{
		TestInterval: time.Hour,
		DBPath:       "./bandwidth.db",
		Port:         8080,
		RunOnStartup: true,
	}

	if v := os.Getenv("TEST_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.TestInterval = d
		}
	}

	if v := os.Getenv("DB_PATH"); v != "" {
		cfg.DBPath = v
	}

	if v := os.Getenv("PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			cfg.Port = p
		}
	}

	if v := os.Getenv("RUN_ON_STARTUP"); v == "false" {
		cfg.RunOnStartup = false
	}

	if v := os.Getenv("ADVERTISED_SPEED_MBPS"); v != "" {
		if s, err := strconv.ParseFloat(v, 64); err == nil {
			cfg.AdvertisedSpeedMbps = s
		}
	}

	return cfg
}
