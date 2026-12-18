package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv      string
	HTTPAddr    string
	DatabaseURL string
	LogLevel    slog.Level

	ESBaseURL              string
	ESUsername             string
	ESPassword             string
	ESAPIKey               string
	ESAllowedIndexPatterns []string
	ESTimeout              time.Duration
	ESMaxQueryBytes        int64
	ESMaxResponseBytes     int64
}

func Load() Config {
	return Config{
		AppEnv: get("APP_ENV", "development"),
		HTTPAddr: get("HTTP_ADDR", ":8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		LogLevel: parseLevel(get("LOG_LEVEL", "info")),
		ESBaseURL: strings.TrimSpace(os.Getenv("ES_BASE_URL")),
		ESUsername: os.Getenv("ES_USERNAME"),
		ESPassword: os.Getenv("ES_PASSWORD"),
		ESAPIKey: os.Getenv("ES_API_KEY"),
		ESAllowedIndexPatterns: splitList(os.Getenv("ES_ALLOWED_INDEX_PATTERNS")),
		ESTimeout: time.Duration(intValue("ES_TIMEOUT_SECONDS", 8)) * time.Second,
		ESMaxQueryBytes: int64(intValue("ES_MAX_QUERY_BYTES", 1<<20)),
		ESMaxResponseBytes: int64(intValue("ES_MAX_RESPONSE_BYTES", 10<<20)),
	}
}

func get(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func intValue(key string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(key))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func splitList(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if item := strings.TrimSpace(part); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func parseLevel(value string) slog.Level {
	switch value {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
