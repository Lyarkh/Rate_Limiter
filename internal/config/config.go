package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	RedisHost            string
	RedisPort            string
	RateLimitIP          int
	RateLimitToken       int
	BlockDurationSeconds int
	WebServerPort        string
}

func Load() (*Config, error) {
	godotenv.Load()

	cfg := &Config{
		RedisHost:            getEnv("REDIS_HOST", "redis"),
		RedisPort:            getEnv("REDIS_PORT", "6379"),
		WebServerPort:        getEnv("WEB_SERVER_PORT", "8080"),
		RateLimitIP:          getEnvAsInt("RATE_LIMIT_IP", 10),
		RateLimitToken:       getEnvAsInt("RATE_LIMIT_TOKEN", 100),
		BlockDurationSeconds: getEnvAsInt("BLOCK_DURATION_SECONDS", 300),
	}

	return cfg, nil
}

func (c *Config) RedisAddr() string {
	return c.RedisHost + ":" + c.RedisPort
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvAsInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}
