// Package config loads Tike-X configuration from environment variables.
//
// For local development, create a `.env` file in the project root and
// load it with a library such as godotenv before calling Load().
package config

import (
	"log"
	"os"
	"strconv"

	"github.com/username/tike_x_be/internal/database"
)

// AppConfig is the top-level application configuration.
type AppConfig struct {
	ServerPort string
	DB         database.Config
}

// Load reads configuration values from environment variables and returns
// an AppConfig ready for use.  Missing or malformed values fall back to
// sensible defaults so the server can start without any configuration for
// quick local testing.
func Load() AppConfig {
	return AppConfig{
		ServerPort: getEnv("SERVER_PORT", "8080"),
		DB: database.Config{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnvInt("DB_PORT", 5432),
			User:     getEnv("DB_USER", "postgres"),
			Password: getEnv("DB_PASSWORD", "postgres"),
			DBName:   getEnv("DB_NAME", "tike_x"),
			SSLMode:  getEnv("DB_SSL_MODE", "disable"),
			TimeZone: getEnv("DB_TIMEZONE", "Asia/Jakarta"),
		},
	}
}

// ── helpers ──────────────────────────────────────────────────────────────────

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		log.Printf("config: invalid integer for %s (%q); using default %d", key, v, fallback)
		return fallback
	}
	return n
}
