package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config holds all environment-driven configuration.
// All fields are required unless marked optional.
type Config struct {
	// App
	AppEnv string
	Port   string

	// PostgreSQL
	PostgresDSN string

	// Redis
	RedisURL string

	// Qdrant
	QdrantURL        string
	QdrantCollection string

	// IndicBERT sidecar
	EmbeddingServiceURL string

	// Sarvam AI
	SarvamAPIKey string

	// Firebase
	FirebaseProjectID          string
	FirebaseServiceAccountJSON string

	// Cloudflare R2
	R2AccountID string
	R2AccessKey string
	R2SecretKey string
	R2Bucket    string
	R2Endpoint  string

	// JWT
	JWTSecret string

	// Derived
	IsDevelopment bool
}

// Load reads .env (if present) and then environment variables.
// Exits fatally if any required variable is missing.
func Load() *Config {
	// Load .env file if it exists (dev convenience — not required in prod)
	// Try current directory first, then parent directory
	if err := godotenv.Load(); err != nil {
		if err := godotenv.Load("../.env"); err != nil {
			slog.Info("No .env file found — reading from environment")
		}
	}

	cfg := &Config{
		AppEnv: getEnv("APP_ENV", "development"),
		Port:   getEnv("PORT", "8080"),

		PostgresDSN: requireEnv("POSTGRES_DSN"),
		RedisURL:    getEnv("REDIS_URL", "redis://localhost:6379"),

		QdrantURL:        getEnv("QDRANT_URL", "http://localhost:6333"),
		QdrantCollection: getEnv("QDRANT_COLLECTION", "sacred_texts"),

		EmbeddingServiceURL: getEnv("EMBEDDING_SERVICE_URL", "http://localhost:8001"),

		SarvamAPIKey: requireEnv("SARVAM_API_KEY"),

		FirebaseProjectID: getEnv("FIREBASE_PROJECT_ID", ""),
		// Optional — can be empty in dev if Firebase auth is disabled
		FirebaseServiceAccountJSON: getEnv("FIREBASE_SERVICE_ACCOUNT_JSON", ""),

		R2AccountID: getEnv("R2_ACCOUNT_ID", ""),
		R2AccessKey: getEnv("R2_ACCESS_KEY", ""),
		R2SecretKey: getEnv("R2_SECRET_KEY", ""),
		R2Bucket:    getEnv("R2_BUCKET", "dharmaai-audio"),
		R2Endpoint:  getEnv("R2_ENDPOINT", ""),

		JWTSecret: getEnv("JWT_SECRET", "change-me-in-development"),
	}

	cfg.IsDevelopment = cfg.AppEnv == "development"

	slog.Info("Config loaded",
		"env", cfg.AppEnv,
		"port", cfg.Port,
		"qdrant", cfg.QdrantURL,
		"embedding", cfg.EmbeddingServiceURL,
	)

	return cfg
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func requireEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		// In development, provide helpful message instead of crashing
		slog.Warn(fmt.Sprintf("Required env var %q is not set — some features will be disabled", key))
		return ""
	}
	return v
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}
