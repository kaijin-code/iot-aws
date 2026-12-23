package device

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"path/filepath"
	"time"

	mqttclient "github.com/kaijin-code/iot-aws/simulator/internal/mqtt"
	"github.com/kaijin-code/iot-aws/simulator/internal/netx"
	"github.com/kaijin-code/iot-aws/simulator/internal/telemetry"
)

const maxPayloadBytes = 5 * 1024

type Config struct {
	ThingName       string
	SecretsDir      string
	Endpoint        string
	Interval        time.Duration
	Count           int
	DisconnectEvery time.Duration
}

type Runner struct {
	cfg    Config
	logger *slog.Logger
	gen    *telemetry.Generator
}

func NewRunner(cfg Config, logger *slog.Logger) (*Runner, error) {
	if cfg.ThingName == "" {
		return nil, errors.New("thing name is required")
	}
	if cfg.Endpoint == "" {
		return nil, errors.New("endpoint is required")
	}
	if cfg.Interval <= 0 {
		cfg.Interval = 60 * time.Second
	}
	if cfg.SecretsDir == "" {
		cfg.SecretsDir = DefaultSecretsDir
	}
	if logger == nil {
		logger = slog.Default()
	}
	gen, err := telemetry.NewGenerator()
	if err != nil {
		return nil, err
	}
	return &Runner{cfg: cfg, logger: logger, gen: gen}, nil
}

func (r *Runner) Run(ctx context.Context) error {
	dir := filepath.Join(r.cfg.SecretsDir, r.cfg.ThingName)
	tlsConfig, err := mqttclient.LoadTLSConfig(
		filepath.Join(dir, RootCAFileName),
		filepath.Join(dir, CertFileName),
		filepath.Join(dir, PrivateKeyFileName),
		serverName(r.cfg.Endpoint),
	)
	if err != nil {
		return fmt.Errorf("load credentials for %s: %w", r.cfg.ThingName, err)
	}

	topic := fmt.Sprintf("edgefleet/v1/%s/telemetry", r.cfg.ThingName)
	backoff := newBackoff()
	dialer := netx.NewDialer()
	published := 0
	attempt := 0

	for {
		if ctx.Err() != nil {
			return nil
		}
		attempt++
		dialEndpoint := r.cfg.Endpoint
		host, port := splitEndpoint(r.cfg.Endpoint)
		if ip, err := dialer.Resolve(ctx, host); err == nil {
			dialEndpoint = net.JoinHostPort(ip, port)
		}
		client := mqttclient.New(mqttclient.Options{
			Endpoint:  dialEndpoint,
			ClientID:  r.cfg.ThingName,
			TLSConfig: tlsConfig,
		})
		r.logger.Info("connecting", "thing_name", r.cfg.ThingName, "endpoint", r.cfg.Endpoint, "attempt", attempt)
		if err := client.Connect(ctx); err != nil {
			delay := backoff.Next()
			r.logger.Warn("connect failed", "thing_name", r.cfg.ThingName, "error", err, "retry_in_ms", delay.Milliseconds())
			if !sleepCtx(ctx, delay) {
				return nil
			}
			continue
		}

		attempt = 0
		backoff.Reset()
		r.logger.Info("connected", "thing_name", r.cfg.ThingName)

		done := r.publishLoop(ctx, client, topic, &published)
		client.Disconnect()
		if done || ctx.Err() != nil || (r.cfg.Count > 0 && published >= r.cfg.Count) {
			return nil
		}

		delay := backoff.Next()
		r.logger.Warn("disconnected, reconnecting", "thing_name", r.cfg.ThingName, "retry_in_ms", delay.Milliseconds())
		if !sleepCtx(ctx, delay) {
			return nil
		}
	}
}

func (r *Runner) publishLoop(ctx context.Context, client *mqttclient.Client, topic string, published *int) bool {
	ticker := time.NewTicker(r.cfg.Interval)
	defer ticker.Stop()

	var disconnectCh <-chan time.Time
	if r.cfg.DisconnectEvery > 0 {
		timer := time.NewTimer(r.cfg.DisconnectEvery)
		defer timer.Stop()
		disconnectCh = timer.C
	}

	for {
		if err := r.publishOnce(ctx, client, topic); err != nil {
			if ctx.Err() != nil {
				return false
			}
			r.logger.Warn("publish failed", "thing_name", r.cfg.ThingName, "error", err)
			return false
		}
		*published++
		if r.cfg.Count > 0 && *published >= r.cfg.Count {
			return true
		}

		select {
		case <-ctx.Done():
			return false
		case <-client.Lost():
			return false
		case <-disconnectCh:
			r.logger.Info("simulating disconnect", "thing_name", r.cfg.ThingName)
			client.Disconnect()
			return false
		case <-ticker.C:
		}
	}
}

func (r *Runner) publishOnce(ctx context.Context, client *mqttclient.Client, topic string) error {
	payload, err := r.gen.Next()
	if err != nil {
		return err
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if len(data) > maxPayloadBytes {
		return fmt.Errorf("telemetry payload too large: %d bytes", len(data))
	}
	start := time.Now()
	if err := client.Publish(ctx, topic, data); err != nil {
		return err
	}
	r.logger.Info("telemetry published",
		"thing_name", r.cfg.ThingName,
		"topic", topic,
		"event_id", payload.EventID,
		"boot_id", payload.BootID,
		"sequence", payload.Sequence,
		"bytes", len(data),
		"latency_ms", time.Since(start).Milliseconds(),
	)
	return nil
}

func splitEndpoint(endpoint string) (host, port string) {
	if h, p, err := net.SplitHostPort(endpoint); err == nil {
		return h, p
	}
	return endpoint, "8883"
}

func serverName(endpoint string) string {
	host, _ := splitEndpoint(endpoint)
	return host
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
