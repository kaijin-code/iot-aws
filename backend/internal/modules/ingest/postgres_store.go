package ingest

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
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
