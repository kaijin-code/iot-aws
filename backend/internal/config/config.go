package config

import (
	"errors"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Addr         string
	DatabaseURL  string
	SessionTTL   time.Duration
	CookieName   string
	CookieSecure bool
	AWSRegion    string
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

	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "ap-northeast-1"
	}

	return Config{
		Addr:         ":" + port,
		DatabaseURL:  databaseURL,
		SessionTTL:   ttl,
		CookieName:   cookieName,
		CookieSecure: os.Getenv("COOKIE_SECURE") == "true",
		AWSRegion:    region,
	}, nil
}

type WorkerConfig struct {
	DatabaseURL     string
	AWSRegion       string
	QueueURL        string
	QueueName       string
	MaxMessages     int32
	WaitTimeSeconds int32
}

func LoadWorker() (WorkerConfig, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return WorkerConfig{}, errors.New("DATABASE_URL is required")
	}

	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "ap-northeast-1"
	}
	queueName := os.Getenv("SQS_QUEUE_NAME")
	if queueName == "" {
		queueName = "edgefleet-ingest"
	}

	maxMessages := int32(10)
	if raw := os.Getenv("WORKER_MAX_MESSAGES"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 10 {
			return WorkerConfig{}, errors.New("WORKER_MAX_MESSAGES must be between 1 and 10")
		}
		maxMessages = int32(v)
	}

	waitSeconds := int32(20)
	if raw := os.Getenv("WORKER_WAIT_SECONDS"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 || v > 20 {
			return WorkerConfig{}, errors.New("WORKER_WAIT_SECONDS must be between 0 and 20")
		}
		waitSeconds = int32(v)
	}

	return WorkerConfig{
		DatabaseURL:     databaseURL,
		AWSRegion:       region,
		QueueURL:        os.Getenv("SQS_QUEUE_URL"),
		QueueName:       queueName,
		MaxMessages:     maxMessages,
		WaitTimeSeconds: waitSeconds,
	}, nil
}
