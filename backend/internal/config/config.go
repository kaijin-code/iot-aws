package config

import (
	"errors"
	"os"
	"time"
)

type Config struct {
	Addr         string
	DatabaseURL  string
	SessionTTL   time.Duration
	CookieName   string
	CookieSecure bool
}

func Load() (Config, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}

	ttl := 12 * time.Hour
	if raw := os.Getenv("SESSION_TTL"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			return Config{}, errors.New("SESSION_TTL must be a positive duration")
		}
		ttl = d
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	cookieName := os.Getenv("SESSION_COOKIE_NAME")
	if cookieName == "" {
		cookieName = "edgefleet_session"
	}

	return Config{
		Addr:         ":" + port,
		DatabaseURL:  databaseURL,
		SessionTTL:   ttl,
		CookieName:   cookieName,
		CookieSecure: os.Getenv("COOKIE_SECURE") == "true",
	}, nil
}
