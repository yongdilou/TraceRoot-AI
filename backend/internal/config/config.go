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
	ESTimestampField       string
	ESRequestIDField       string
	ESTraceIDField         string
	ESBusinessIDField      string
	ESServiceField         string
	ESCommitSHAField       string
	ESDeploymentIDField    string
	ESEnvironmentField     string

	AuthIntrospectionURL string
	AuthIssuer            string
	AuthAudience          string
	AuthClientID          string
	AuthClientSecret      string
	AuthSystemAdmins      []string
	AuthTimeout           time.Duration

	GitMirrorRoot    string
	GitBinary        string
	GitMaxBlobBytes  int64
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
		ESTimestampField: get("ES_TIMESTAMP_FIELD", "@timestamp"),
		ESRequestIDField: get("ES_REQUEST_ID_FIELD", "request_id.keyword"),
		ESTraceIDField: get("ES_TRACE_ID_FIELD", "trace_id.keyword"),
		ESBusinessIDField: get("ES_BUSINESS_ID_FIELD", "business_id.keyword"),
		ESServiceField: get("ES_SERVICE_FIELD", "service.keyword"),
		ESCommitSHAField: get("ES_COMMIT_SHA_FIELD", "git_commit_sha.keyword"),
		ESDeploymentIDField: get("ES_DEPLOYMENT_ID_FIELD", "deployment_id.keyword"),
		ESEnvironmentField: get("ES_ENVIRONMENT_FIELD", "environment.keyword"),
		AuthIntrospectionURL: strings.TrimSpace(os.Getenv("AUTH_INTROSPECTION_URL")),
		AuthIssuer: strings.TrimSpace(os.Getenv("AUTH_ISSUER")),
		AuthAudience: strings.TrimSpace(os.Getenv("AUTH_AUDIENCE")),
		AuthClientID: strings.TrimSpace(os.Getenv("AUTH_CLIENT_ID")),
		AuthClientSecret: os.Getenv("AUTH_CLIENT_SECRET"),
		AuthSystemAdmins: splitList(os.Getenv("AUTH_SYSTEM_ADMIN_SUBJECTS")),
		AuthTimeout: time.Duration(intValue("AUTH_TIMEOUT_SECONDS", 3)) * time.Second,
		GitMirrorRoot: strings.TrimSpace(os.Getenv("GIT_MIRROR_ROOT")),
		GitBinary: get("GIT_BINARY", "git"),
		GitMaxBlobBytes: int64(intValue("GIT_MAX_BLOB_BYTES", 2<<20)),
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
