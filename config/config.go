package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	TestInterval        time.Duration
	DBPath              string
	Port                int
	BindAddr            string // empty listens on all interfaces
	RunOnStartup        bool
	AdvertisedSpeedMbps float64
}

// minTestInterval stops a typo from saturating the connection continuously.
const minTestInterval = time.Minute

func Load() (*Config, error) {
	cfg := &Config{
		TestInterval: time.Hour,
		DBPath:       "./bandwidth.db",
		Port:         8080,
		RunOnStartup: true,
	}

	if v := os.Getenv("TEST_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < minTestInterval {
			return nil, fmt.Errorf("TEST_INTERVAL %q: want a duration of at least %s", v, minTestInterval)
		}
		cfg.TestInterval = d
	}

	if v := os.Getenv("DB_PATH"); v != "" {
		cfg.DBPath = v
	}

	cfg.BindAddr = os.Getenv("BIND_ADDR")

	if v := os.Getenv("PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("PORT %q: want a number from 1 to 65535", v)
		}
		cfg.Port = p
	}

	if v := os.Getenv("RUN_ON_STARTUP"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("RUN_ON_STARTUP %q: want true or false", v)
		}
		cfg.RunOnStartup = b
	}

	if v := os.Getenv("ADVERTISED_SPEED_MBPS"); v != "" {
		s, err := strconv.ParseFloat(v, 64)
		if err != nil || !(s > 0) {
			return nil, fmt.Errorf("ADVERTISED_SPEED_MBPS %q: want a positive number", v)
		}
		cfg.AdvertisedSpeedMbps = s
	}

	return cfg, nil
}
