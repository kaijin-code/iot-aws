package ingest

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) FindDeviceByThingName(ctx context.Context, thingName string) (*Device, error) {
	var device Device
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, organization_id::text FROM devices WHERE thing_name = $1`, thingName,
	).Scan(&device.ID, &device.OrganizationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrDeviceNotFound
	}
	if err != nil {
		return nil, err
	}
	return &device, nil
}

func (s *PostgresStore) InsertTelemetry(ctx context.Context, rec TelemetryRecord) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
INSERT INTO device_telemetry
  (organization_id, device_id, event_id, boot_id, sequence, occurred_at,
   temperature_c, humidity_pct, vibration_mm_s, voltage_v, operating_state, raw_payload)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::jsonb)
ON CONFLICT DO NOTHING`,
		rec.OrganizationID, rec.DeviceID, rec.EventID, rec.BootID, rec.Sequence, rec.OccurredAt,
		rec.TemperatureC, rec.HumidityPct, rec.VibrationMmS, rec.VoltageV, rec.OperatingState,
		string(rec.RawPayload),
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *PostgresStore) HandleConfigAck(ctx context.Context, device *Device, ack ConfigAck) (Outcome, string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback(ctx)

	var jobID, jobStatus string
	var jobRevision int64
	var shadowVersion pgtype.Int8
	err = tx.QueryRow(ctx,
		`SELECT id::text, revision, status, shadow_version
		 FROM config_jobs
		 WHERE device_id = $1 AND status IN ('PENDING', 'SUBMITTING', 'SENT')
		 ORDER BY created_at DESC
		 LIMIT 1
		 FOR UPDATE`,
		device.ID,
	).Scan(&jobID, &jobRevision, &jobStatus, &shadowVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return OutcomeIgnored, "no unfinished config job", nil
	}
	if err != nil {
		return "", "", err
	}
	if ack.ConfigJobID != "" && ack.ConfigJobID != jobID {
		return OutcomeIgnored, "configJobId mismatch", nil
	}
	if ack.Revision != jobRevision {
		return OutcomeIgnored, "revision mismatch", nil
	}
	if shadowVersion.Valid && ack.ShadowVersion > 0 && shadowVersion.Int64 != ack.ShadowVersion {
		return OutcomeIgnored, "shadowVersion mismatch", nil
	}

	if _, err := tx.Exec(ctx,
		`UPDATE config_jobs
		 SET status = $1, error_code = NULLIF($2, ''), error_message = NULLIF($3, ''),
		     completed_at = now(), updated_at = now()
		 WHERE id = $4`,
		ack.Status, ack.ErrorCode, ack.ErrorMessage, jobID,
	); err != nil {
		return "", "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", "", err
	}
	return OutcomeApplied, "", nil
}

func (s *PostgresStore) InsertEvent(ctx context.Context, rec EventRecord) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
INSERT INTO device_events
  (organization_id, device_id, event_id, event_type, severity, occurred_at, payload)
VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb)
ON CONFLICT (device_id, event_id) DO NOTHING`,
		rec.OrganizationID, rec.DeviceID, rec.EventID, rec.EventType, rec.Severity, rec.OccurredAt,
		string(rec.RawPayload),
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *PostgresStore) TouchHeartbeat(ctx context.Context, deviceID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE devices SET last_seen_at = now() WHERE id = $1`, deviceID)
	return err
}

func (s *PostgresStore) UpdateConnectionStatus(ctx context.Context, device *Device, status string, eventTime time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
UPDATE devices
SET connection_status = $2,
    connection_event_time = $3,
    last_connected_at = CASE WHEN $2 = 'ONLINE' THEN $3 ELSE last_connected_at END,
    updated_at = now()
WHERE id = $1
  AND (connection_event_time IS NULL OR connection_event_time <= $3)`,
		device.ID, status, eventTime,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
