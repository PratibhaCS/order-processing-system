package config

import (
	"os"
	"time"
)

type Config struct {
	Port           string
	DatabaseURL    string
	WorkerInterval time.Duration
}

func Load() Config {
	interval, err := time.ParseDuration(get("WORKER_INTERVAL", "5m"))
	if err != nil || interval <= 0 {
		interval = 5 * time.Minute
	}
	return Config{Port: get("APP_PORT", "8080"), DatabaseURL: get("DATABASE_URL", "host=localhost user=postgres password=postgres dbname=orders port=5432 sslmode=disable TimeZone=UTC"), WorkerInterval: interval}
}
func get(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
