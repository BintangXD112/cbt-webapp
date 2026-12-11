package config

import (
	"errors"
	"os"
	"strings"
	"time"
)

type Config struct {
	Environment, Address, DatabaseURL, WebOrigin, SessionSecret string
	SessionTTL                                                  time.Duration
}

func Load() (Config, error) {
	c := Config{Environment: env("APP_ENV", "development"), Address: env("API_ADDR", ":8080"), DatabaseURL: os.Getenv("DATABASE_URL"), WebOrigin: env("WEB_ORIGIN", "http://localhost:3000"), SessionSecret: os.Getenv("SESSION_SECRET")}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is required")
	}
	if len(c.SessionSecret) < 32 {
		return c, errors.New("SESSION_SECRET must contain at least 32 characters")
	}
	ttl, err := time.ParseDuration(env("SESSION_TTL", "12h"))
	if err != nil || ttl <= 0 {
		return c, errors.New("SESSION_TTL must be a positive duration")
	}
	c.SessionTTL = ttl
	if c.Environment == "production" && strings.HasPrefix(c.WebOrigin, "http://") {
		return c, errors.New("WEB_ORIGIN must use HTTPS in production")
	}
	return c, nil
}
func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
