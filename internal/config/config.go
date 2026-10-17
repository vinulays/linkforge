package config

import (
	"fmt"
	"net"
	"os"
)

type Config struct {
	Environment string
	HTTPPort    string
	BaseURL     string
}

func Load() (Config, error) {
	cfg := Config{
		Environment: getEnv("APP_ENV", "development"),
		HTTPPort:    getEnv("HTTP_PORT", "8080"),
		BaseURL:     getEnv("BASE_URL", "http://localhost:8080"),
	}

	if cfg.HTTPPort == "" {
		return Config{}, fmt.Errorf("HTTP_PORT cannot be empty")
	}

	if _, err := net.LookupPort("tcp", cfg.HTTPPort); err != nil {
		return Config{}, fmt.Errorf("invalid HTTP_PORT: %w", err)
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}

	return fallback
}
