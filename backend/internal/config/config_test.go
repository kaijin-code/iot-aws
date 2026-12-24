package config

import (
	"testing"
	"time"
)

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when DATABASE_URL is empty")
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("PORT", "")
	t.Setenv("SESSION_TTL", "")
	t.Setenv("SESSION_COOKIE_NAME", "")
	t.Setenv("COOKIE_SECURE", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Addr != ":8080" {
		t.Errorf("Addr = %q, want :8080", cfg.Addr)
	}
	if cfg.CookieName != "edgefleet_session" {
		t.Errorf("CookieName = %q", cfg.CookieName)
	}
	if cfg.SessionTTL.Hours() != 12 {
		t.Errorf("SessionTTL = %v, want 12h", cfg.SessionTTL)
	}
	if cfg.CookieSecure {
		t.Error("CookieSecure should default to false")
	}
}

func TestLoadCustom(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("PORT", "9090")
	t.Setenv("SESSION_TTL", "1h")
	t.Setenv("SESSION_COOKIE_NAME", "sid")
	t.Setenv("COOKIE_SECURE", "true")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Addr != ":9090" || cfg.SessionTTL.Hours() != 1 || cfg.CookieName != "sid" || !cfg.CookieSecure {
		t.Errorf("unexpected config: %+v", cfg)
	}
}

func TestLoadInvalidTTL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("SESSION_TTL", "not-a-duration")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid SESSION_TTL")
	}
}

func TestLoadWorkerDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	for _, key := range []string{
		"AWS_REGION", "SQS_QUEUE_NAME", "SQS_QUEUE_URL", "WORKER_MAX_MESSAGES",
		"WORKER_WAIT_SECONDS", "CONFIG_ACK_TIMEOUT", "CONFIG_TIMEOUT_SCAN_INTERVAL",
		"HEARTBEAT_TIMEOUT", "CONNECTION_SCAN_INTERVAL",
	} {
		t.Setenv(key, "")
	}

	cfg, err := LoadWorker()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.AWSRegion != "ap-northeast-1" || cfg.QueueName != "edgefleet-ingest" {
		t.Errorf("unexpected region/queue: %+v", cfg)
	}
	if cfg.MaxMessages != 10 || cfg.WaitTimeSeconds != 20 {
		t.Errorf("unexpected poll params: %+v", cfg)
	}
	if cfg.ConfigAckTimeout != 120*time.Second || cfg.TimeoutScanInterval != 5*time.Second {
		t.Errorf("unexpected config timeout defaults: %+v", cfg)
	}
	if cfg.HeartbeatTimeout != 180*time.Second || cfg.ConnectionScanInterval != 10*time.Second {
		t.Errorf("unexpected heartbeat defaults: %+v", cfg)
	}
}

func TestLoadWorkerInvalidEnv(t *testing.T) {
	cases := []struct {
		key   string
		value string
	}{
		{"CONFIG_ACK_TIMEOUT", "not-a-duration"},
		{"CONFIG_ACK_TIMEOUT", "0s"},
		{"CONFIG_TIMEOUT_SCAN_INTERVAL", "bad"},
		{"HEARTBEAT_TIMEOUT", "-1s"},
		{"CONNECTION_SCAN_INTERVAL", "bad"},
		{"WORKER_MAX_MESSAGES", "11"},
		{"WORKER_WAIT_SECONDS", "21"},
	}
	for _, tc := range cases {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://example")
			t.Setenv(tc.key, tc.value)
			if _, err := LoadWorker(); err == nil {
				t.Fatalf("expected error for %s=%s", tc.key, tc.value)
			}
		})
	}
}
