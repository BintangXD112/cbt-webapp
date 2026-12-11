package config

import (
	"errors"
	"net/url"
	"os"
	"time"
)

type Config struct {
	Environment, Address, DatabaseURL, WebOrigin string
	SessionTTL                                   time.Duration
	Vercel                                       bool
}

func Load() (Config, error) {
	isVercel := os.Getenv("VERCEL") == "1"
	defaultEnv, defaultOrigin := "development", "http://localhost:3000"
	if isVercel {
		defaultEnv = "production"
		if host := os.Getenv("VERCEL_URL"); host != "" {
			defaultOrigin = "https://" + host
		}
	}
	c := Config{Environment: env("APP_ENV", defaultEnv), Address: env("API_ADDR", ":8080"), DatabaseURL: os.Getenv("DATABASE_URL"), WebOrigin: env("WEB_ORIGIN", defaultOrigin), Vercel: isVercel}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is required")
	}
	ttl, err := time.ParseDuration(env("SESSION_TTL", "12h"))
	if err != nil || ttl <= 0 {
		return c, errors.New("SESSION_TTL must be a positive duration")
	}
	c.SessionTTL = ttl
	origin, err := url.Parse(c.WebOrigin)
	if err != nil || origin.Hostname() == "" || origin.User != nil || origin.Path != "" ||
		origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" ||
		(origin.Scheme != "https" && (c.Environment == "production" || origin.Scheme != "http")) {
		return c, errors.New("WEB_ORIGIN must be an exact origin and use HTTPS in production")
	}
	return c, nil
}
func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
