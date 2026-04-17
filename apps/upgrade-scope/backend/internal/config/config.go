package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr          string
	DatabaseURL       string
	GitHubToken       string
	MigrationsDir     string
	StaticDir         string
	RequireAuth       bool
	BFFSharedSecret   string
	ReadHeaderTimeout time.Duration
	ShutdownTimeout   time.Duration
	ProbeTimeout      time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:          envString("HTTP_ADDR", ":8080"),
		DatabaseURL:       envString("DATABASE_URL", ""),
		GitHubToken:       envString("GITHUB_TOKEN", ""),
		MigrationsDir:     envString("MIGRATIONS_DIR", "migrations"),
		StaticDir:         envString("STATIC_DIR", "../frontend/dist"),
		RequireAuth:       envBool("REQUIRE_AUTH", false),
		BFFSharedSecret:   envString("BFF_SHARED_SECRET", ""),
		ReadHeaderTimeout: envDuration("READ_HEADER_TIMEOUT", 5*time.Second),
		ShutdownTimeout:   envDuration("SHUTDOWN_TIMEOUT", 10*time.Second),
		ProbeTimeout:      envDuration("PROBE_TIMEOUT", 2*time.Second),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	return cfg, nil
}

func envString(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	if parsed, err := time.ParseDuration(value); err == nil {
		return parsed
	}

	if seconds, err := strconv.Atoi(value); err == nil {
		return time.Duration(seconds) * time.Second
	}

	return fallback
}

func envBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}

	return parsed
}
