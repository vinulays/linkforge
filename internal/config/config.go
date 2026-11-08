package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	Environment      string
	HTTPPort         string
	BaseURL          string
	AWSRegion        string
	DynamoDBEndpoint string
	DynamoDBTable    string
}

func Load() (Config, error) {
	cfg := Config{
		Environment:      getEnv("APP_ENV", "development"),
		HTTPPort:         getEnv("HTTP_PORT", "8080"),
		BaseURL:          getEnv("BASE_URL", "http://localhost:8080"),
		AWSRegion:        getEnv("AWS_REGION", "us-east-1"),
		DynamoDBEndpoint: os.Getenv("DYNAMODB_ENDPOINT"),
		DynamoDBTable:    getEnv("DYNAMODB_TABLE", "linkforge-links"),
	}

	if _, err := net.LookupPort("tcp", cfg.HTTPPort); err != nil {
		return Config{}, fmt.Errorf("invalid HTTP_PORT: %w", err)
	}

	base, err := url.Parse(cfg.BaseURL)

	if err != nil ||
		(base.Scheme != "http" && base.Scheme != "https") ||
		base.Host == "" ||
		base.User != nil ||
		base.Path != "" ||
		base.RawQuery != "" ||
		base.Fragment != "" {
		return Config{}, fmt.Errorf("invalid BASE_URL")
	}

	if strings.TrimSpace(cfg.AWSRegion) == "" {
		return Config{}, fmt.Errorf("aws region cannot be empty")
	}

	if strings.TrimSpace(cfg.DynamoDBTable) == "" {
		return Config{}, fmt.Errorf("dynamodb table cannot be empty")
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}

	return fallback
}
