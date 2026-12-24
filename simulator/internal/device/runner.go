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
	"github.com/kaijin-code/iot-aws/simulator/internal/shadow"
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

type rxMessage struct {
	topic   string
	payload []byte
}

type shadowState struct {
	applied       *shadow.Config
	appliedAt     time.Time
	shadowVersion int64
	startedAt     time.Time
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
	state := &shadowState{startedAt: time.Now()}
	published := 0
	attempt := 0

	for {
		if ctx.Err() != nil {
			return nil
		}
		attempt++

		dialEndpoint := r.cfg.Endpoint
		host, port := splitEndpoint(r.cfg.Endpoint)
		if ip, resolveErr := dialer.Resolve(ctx, host, port); resolveErr == nil {
			dialEndpoint = net.JoinHostPort(ip, port)
		} else if ctx.Err() == nil {
			delay := backoff.Next()
			r.logger.Warn("resolve endpoint failed", "thing_name", r.cfg.ThingName, "error", resolveErr, "retry_in_ms", delay.Milliseconds())
			if !sleepCtx(ctx, delay) {
				return nil
			}
			continue
		} else {
			return nil
		}

		msgCh := make(chan rxMessage, 32)
		client := mqttclient.New(mqttclient.Options{
			Endpoint:  dialEndpoint,
			ClientID:  r.cfg.ThingName,
			TLSConfig: tlsConfig,
			OnMessage: func(topic string, payload []byte) {
				select {
				case msgCh <- rxMessage{topic: topic, payload: payload}:
				default:
				}
			},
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

		if err := r.startShadowSync(ctx, client); err != nil {
			if ctx.Err() != nil {
				client.Disconnect()
				return nil
			}
			r.logger.Warn("shadow sync setup failed", "thing_name", r.cfg.ThingName, "error", err)
			client.Disconnect()
			delay := backoff.Next()
			r.logger.Warn("disconnected, reconnecting", "thing_name", r.cfg.ThingName, "retry_in_ms", delay.Milliseconds())
			if !sleepCtx(ctx, delay) {
				return nil
			}
			continue
		}

		done := r.publishLoop(ctx, client, topic, &published, msgCh, state)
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

func (r *Runner) startShadowSync(ctx context.Context, client *mqttclient.Client) error {
	base := fmt.Sprintf("$aws/things/%s/shadow/name/config", r.cfg.ThingName)
	topics := []string{
		base + "/get/accepted",
		base + "/get/rejected",
		base + "/update/accepted",
		base + "/update/rejected",
		base + "/update/delta",
	}
	for _, topic := range topics {
		if err := client.Subscribe(ctx, topic, 1); err != nil {
			return fmt.Errorf("subscribe %s: %w", topic, err)
		}
	}
	if err := client.Publish(ctx, base+"/get", []byte{}); err != nil {
		return fmt.Errorf("shadow get: %w", err)
	}
	return nil
}

func (r *Runner) publishLoop(ctx context.Context, client *mqttclient.Client, topic string, published *int, msgCh <-chan rxMessage, state *shadowState) bool {
	if err := r.publishTelemetry(ctx, client, topic); err != nil {
		if ctx.Err() == nil {
			r.logger.Warn("publish failed", "thing_name", r.cfg.ThingName, "error", err)
		}
		return false
	}
	*published++
	if r.cfg.Count > 0 && *published >= r.cfg.Count {
		return true
	}

	ticker := time.NewTicker(r.cfg.Interval)
	defer ticker.Stop()

	var disconnectCh <-chan time.Time
	if r.cfg.DisconnectEvery > 0 {
		timer := time.NewTimer(r.cfg.DisconnectEvery)
		defer timer.Stop()
		disconnectCh = timer.C
	}

	for {
		select {
		case <-ctx.Done():
			return false
		case <-client.Lost():
			return false
		case <-disconnectCh:
			r.logger.Info("simulating disconnect", "thing_name", r.cfg.ThingName)
			client.Disconnect()
			return false
		case msg := <-msgCh:
			if err := r.handleShadowMessage(ctx, client, state, msg); err != nil {
				if ctx.Err() == nil {
					r.logger.Warn("shadow message handling failed", "thing_name", r.cfg.ThingName, "error", err)
				}
				return false
			}
		case <-ticker.C:
			if err := r.publishTelemetry(ctx, client, topic); err != nil {
				if ctx.Err() == nil {
					r.logger.Warn("publish failed", "thing_name", r.cfg.ThingName, "error", err)
				}
				return false
			}
			*published++
			if r.cfg.Count > 0 && *published >= r.cfg.Count {
				return true
			}
		}
	}
}

func (r *Runner) publishTelemetry(ctx context.Context, client *mqttclient.Client, topic string) error {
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

func (r *Runner) handleShadowMessage(ctx context.Context, client *mqttclient.Client, state *shadowState, msg rxMessage) error {
	base := fmt.Sprintf("$aws/things/%s/shadow/name/config", r.cfg.ThingName)
	switch msg.topic {
	case base + "/get/accepted":
		doc, err := shadow.ParseDocument(msg.payload)
		if err != nil {
			r.logger.Warn("invalid shadow document", "thing_name", r.cfg.ThingName, "error", err)
			return nil
		}
		if doc.Version > state.shadowVersion {
			state.shadowVersion = doc.Version
		}
		if doc.State.Desired != nil && len(doc.State.Desired.Config) > 0 {
			return r.applyDesiredConfig(ctx, client, state, doc.State.Desired.Config, doc.Version)
		}
		return nil
	case base + "/update/delta":
		delta, err := shadow.ParseDelta(msg.payload)
		if err != nil {
			r.logger.Warn("invalid shadow delta", "thing_name", r.cfg.ThingName, "error", err)
			return nil
		}
		if delta.Version > state.shadowVersion {
			state.shadowVersion = delta.Version
		}
		if len(delta.State.Config) == 0 {
			return nil
		}
		return r.applyDesiredConfig(ctx, client, state, delta.State.Config, delta.Version)
	case base + "/update/accepted":
		if v := shadow.ParseVersion(msg.payload); v > state.shadowVersion {
			state.shadowVersion = v
		}
		return nil
	case base + "/get/rejected", base + "/update/rejected":
		r.logger.Warn("shadow request rejected",
			"thing_name", r.cfg.ThingName, "topic", msg.topic, "payload", string(msg.payload))
		return nil
	default:
		return nil
	}
}

func (r *Runner) applyDesiredConfig(ctx context.Context, client *mqttclient.Client, state *shadowState, patch json.RawMessage, desiredVersion int64) error {
	base := fmt.Sprintf("$aws/things/%s/shadow/name/config", r.cfg.ThingName)
	ackTopic := fmt.Sprintf("edgefleet/v1/%s/config/ack", r.cfg.ThingName)

	cfg, err := shadow.MergeConfig(state.applied, patch)
	if err != nil {
		revision := shadow.ExtractRevision(patch)
		r.logger.Warn("config rejected", "thing_name", r.cfg.ThingName, "revision", revision, "error", err)
		eventID, idErr := telemetry.NewEventID()
		if idErr != nil {
			return idErr
		}
		ack, ackErr := shadow.BuildACKPayload(eventID, "FAILED", revision, desiredVersion, time.Time{}, "INVALID_CONFIG", err.Error())
		if ackErr != nil {
			return ackErr
		}
		return client.Publish(ctx, ackTopic, ack)
	}
	if state.applied != nil && cfg.Revision <= state.applied.Revision {
		return nil
	}

	if !sleepCtx(ctx, 100*time.Millisecond) {
		return ctx.Err()
	}
	appliedAt := time.Now().UTC()
	state.applied = cfg
	state.appliedAt = appliedAt
	if desiredVersion > state.shadowVersion {
		state.shadowVersion = desiredVersion
	}

	reported, err := shadow.BuildReportedUpdate(*cfg, appliedAt, int64(time.Since(state.startedAt).Seconds()))
	if err != nil {
		return err
	}
	if err := client.Publish(ctx, base+"/update", reported); err != nil {
		return err
	}

	eventID, err := telemetry.NewEventID()
	if err != nil {
		return err
	}
	ack, err := shadow.BuildACKPayload(eventID, "APPLIED", cfg.Revision, desiredVersion, appliedAt, "", "")
	if err != nil {
		return err
	}
	if err := client.Publish(ctx, ackTopic, ack); err != nil {
		return err
	}

	r.logger.Info("config applied",
		"thing_name", r.cfg.ThingName,
		"revision", cfg.Revision,
		"shadow_version", desiredVersion,
		"sampling_interval_sec", cfg.SamplingIntervalSec,
		"temperature_high_c", cfg.TemperatureHighC,
		"vibration_high_mm_s", cfg.VibrationHighMmS,
		"operating_mode", cfg.OperatingMode,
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
