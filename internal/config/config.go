package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	PostgresDSN         string
	RedisAddr           string
	EvaluatorBaseURL    string
	HTTPAddr            string
	WorkersUpload       int
	WorkersRebalance    int
	OutboxBatchLimit    int
	OutboxPollInterval  time.Duration
	OutboxMaxIdleBackoff time.Duration
}

func Load() Config {
	return Config{
		PostgresDSN:          getenv("POSTGRES_DSN", "postgres://user:pass@localhost:5432/nuage?sslmode=disable"),
		RedisAddr:            getenv("REDIS_ADDR", "localhost:6379"),
		EvaluatorBaseURL:     getenv("EVALUATOR_BASE_URL", "http://localhost:9090"),
		HTTPAddr:             getenv("HTTP_ADDR", ":8080"),
		WorkersUpload:        atoi("WORKERS_UPLOAD", 2),
		WorkersRebalance:     atoi("WORKERS_REBALANCE", 8),
		OutboxBatchLimit:     atoi("OUTBOX_BATCH_LIMIT", 25),
		OutboxPollInterval:   adur("OUTBOX_POLL_INTERVAL_MS", 300*time.Millisecond),
		OutboxMaxIdleBackoff: adur("OUTBOX_MAX_IDLE_BACKOFF_MS", 2*time.Second),
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" { return v }
	return def
}
func atoi(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if i, err := strconv.Atoi(v); err == nil { return i }
	}
	return def
}
func adur(k string, def time.Duration) time.Duration {
	if v := os.Getenv(k); v != "" {
		if ms, err := strconv.Atoi(v); err == nil { return time.Duration(ms) * time.Millisecond }
	}
	return def
}