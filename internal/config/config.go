package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	ServerPort    string
	DBDriver      string
	DBDSN         string
	MinioEndpoint string
	MinioAccessKey string
	MinioSecretKey string
	MinioBucket    string
	MinioUseSSL    bool
	DefaultOwnerID uint64
	// AI config
	AIEnabled            bool
	AIWorkerConcurrency  int
	AIAutoAnalyzeOnUpload bool
	OpenAIAPIKey         string
	OpenAIAPIBase        string
	WhisperAPIKey        string
	WhisperModel         string
}

func LoadFromEnv() (Config, error) {
	var cfg Config

	cfg.ServerPort = getenvDefault("PORT", "8080")
	cfg.DBDriver = getenvDefault("DB_DRIVER", "postgres")
	cfg.DBDSN = os.Getenv("DB_DSN")
	if cfg.DBDSN == "" {
		return Config{}, fmt.Errorf("DB_DSN is required")
	}

	cfg.MinioEndpoint = os.Getenv("MINIO_ENDPOINT")
	cfg.MinioAccessKey = os.Getenv("MINIO_ACCESS_KEY")
	cfg.MinioSecretKey = os.Getenv("MINIO_SECRET_KEY")
	cfg.MinioBucket = getenvDefault("MINIO_BUCKET", "nas")
	if cfg.MinioEndpoint == "" || cfg.MinioAccessKey == "" || cfg.MinioSecretKey == "" {
		return Config{}, fmt.Errorf("MINIO_ENDPOINT/MINIO_ACCESS_KEY/MINIO_SECRET_KEY is required")
	}

	cfg.MinioUseSSL = parseBoolDefault(getenvDefault("MINIO_USE_SSL", "false"), false)
	cfg.DefaultOwnerID = parseUintDefault(getenvDefault("DEFAULT_OWNER_ID", "0"), 0)

	// AI config
	cfg.AIEnabled = parseBoolDefault(getenvDefault("AI_ENABLED", "true"), true)
	cfg.AIWorkerConcurrency = parseIntDefault(getenvDefault("AI_WORKER_CONCURRENCY", "2"), 2)
	cfg.AIAutoAnalyzeOnUpload = parseBoolDefault(getenvDefault("AI_AUTO_ANALYZE_ON_UPLOAD", "true"), true)
	cfg.OpenAIAPIKey = os.Getenv("OPENAI_API_KEY")
	cfg.OpenAIAPIBase = getenvDefault("OPENAI_API_BASE", "https://api.openai.com/v1")
	cfg.WhisperAPIKey = os.Getenv("WHISPER_API_KEY")
	cfg.WhisperModel = getenvDefault("WHISPER_MODEL", "whisper-1")

	return cfg, nil
}

func getenvDefault(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}

func parseBoolDefault(s string, def bool) bool {
	v, err := strconv.ParseBool(s)
	if err != nil {
		return def
	}
	return v
}

func parseUintDefault(s string, def uint64) uint64 {
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return def
	}
	return v
}

func parseIntDefault(s string, def int) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}

