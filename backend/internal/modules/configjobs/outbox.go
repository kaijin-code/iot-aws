package configjobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	shadowclient "github.com/kaijin-code/iot-aws/backend/internal/platform/aws/shadow"
)

type ShadowUpdater interface {
	GetThingShadow(ctx context.Context, thingName, shadowName string) (*shadowclient.Document, error)
	UpdateThingShadow(ctx context.Context, thingName, shadowName string, payload []byte) (*shadowclient.Document, error)
}

type Publisher struct {
	pool     *pgxpool.Pool
	shadow   ShadowUpdater
	logger   *slog.Logger
	interval time.Duration
}

func NewPublisher(pool *pgxpool.Pool, shadow ShadowUpdater, logger *slog.Logger) *Publisher {
	return &Publisher{
		pool:     pool,
		shadow:   shadow,
		logger:   logger,
		interval: 2 * time.Second,
	}
}

func (p *Publisher) Run(ctx context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()
	for {
		if err := p.ProcessPending(ctx); err != nil && ctx.Err() == nil {
			p.logger.Error("outbox cycle failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type outboxEvent struct {
	ID        int64
	EventType string
	Payload   []byte
}

func (p *Publisher) ProcessPending(ctx context.Context) error {
	rows, err := p.pool.Query(ctx,
		`SELECT id, event_type, payload FROM outbox_events WHERE status = 'pending' ORDER BY id LIMIT 20`)
	if err != nil {
		return err
	}
	var events []outboxEvent
	for rows.Next() {
		var ev outboxEvent
		if err := rows.Scan(&ev.ID, &ev.EventType, &ev.Payload); err != nil {
			rows.Close()
			return err
		}
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, ev := range events {
		if ctx.Err() != nil {
			return nil
		}
		if err := p.publishEvent(ctx, ev); err != nil {
			p.logger.Warn("outbox event publish failed",
				"outbox_id", ev.ID, "event_type", ev.EventType, "error", err)
			_, _ = p.pool.Exec(ctx,
				`UPDATE outbox_events SET attempts = attempts + 1, last_error = $2 WHERE id = $1`,
				ev.ID, err.Error())
			continue
		}
		if _, err := p.pool.Exec(ctx,
			`UPDATE outbox_events SET status = 'published', attempts = attempts + 1, last_error = NULL, published_at = now() WHERE id = $1`,
			ev.ID); err != nil {
			return fmt.Errorf("mark outbox event published: %w", err)
		}
	}
	return nil
}

func (p *Publisher) publishEvent(ctx context.Context, ev outboxEvent) error {
	switch ev.EventType {
	case "config_job.submit":
		var payload outboxPayload
		if err := json.Unmarshal(ev.Payload, &payload); err != nil {
			return fmt.Errorf("decode outbox payload: %w", err)
		}
		return p.publishConfigJob(ctx, payload)
	default:
		p.logger.Warn("unknown outbox event type skipped", "event_type", ev.EventType)
		return nil
	}
}

func (p *Publisher) publishConfigJob(ctx context.Context, payload outboxPayload) error {
	var status string
	if err := p.pool.QueryRow(ctx,
		`SELECT status FROM config_jobs WHERE id = $1`, payload.JobID,
	).Scan(&status); err != nil {
		return fmt.Errorf("load config job: %w", err)
	}
	if status != "PENDING" {
		p.logger.Info("config job not pending, skip shadow publish",
			"job_id", payload.JobID, "status", status)
		return nil
	}

	doc, err := p.updateShadowWithRetry(ctx, payload)
	if err != nil {
		return err
	}

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var updatedID string
	err = tx.QueryRow(ctx,
		`UPDATE config_jobs SET status = 'SENT', shadow_version = $2, sent_at = now(), updated_at = now()
		 WHERE id = $1 AND status = 'PENDING'
		 RETURNING id::text`,
		payload.JobID, doc.Version,
	).Scan(&updatedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO device_shadow_snapshots (device_id, shadow_name, shadow_version, desired_state, reported_state)
		 VALUES ($1, 'config', $2, $3::jsonb, $4::jsonb)`,
		payload.DeviceID, doc.Version,
		rawStateParam(doc.State["desired"]), rawStateParam(doc.State["reported"]),
	); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	p.logger.Info("config job published to shadow",
		"job_id", payload.JobID,
		"thing_name", payload.ThingName,
		"revision", payload.Revision,
		"shadow_version", doc.Version,
	)
	return nil
}

func (p *Publisher) updateShadowWithRetry(ctx context.Context, payload outboxPayload) (*shadowclient.Document, error) {
	state := map[string]any{"desired": map[string]any{"config": payload.DesiredConfig}}
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		update := map[string]any{"state": state}
		current, err := p.shadow.GetThingShadow(ctx, payload.ThingName, "config")
		switch {
		case err == nil:
			update["version"] = current.Version
		case errors.Is(err, shadowclient.ErrNotFound):
		default:
			return nil, err
		}
		data, err := json.Marshal(update)
		if err != nil {
			return nil, err
		}
		doc, err := p.shadow.UpdateThingShadow(ctx, payload.ThingName, "config", data)
		if err == nil {
			return doc, nil
		}
		lastErr = err
		if errors.Is(err, shadowclient.ErrVersionConflict) {
			continue
		}
		return nil, err
	}
	return nil, fmt.Errorf("shadow update version conflict after retries: %w", lastErr)
}

func rawStateParam(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return string(raw)
}
