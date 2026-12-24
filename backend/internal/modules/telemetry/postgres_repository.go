package telemetry

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) GetDevice(ctx context.Context, orgID, deviceID string) (*DeviceInfo, error) {
	if !uuidPattern.MatchString(deviceID) || !uuidPattern.MatchString(orgID) {
		return nil, ErrDeviceNotFound
	}
	var device DeviceInfo
	err := r.pool.QueryRow(ctx,
		`SELECT id::text, thing_name FROM devices WHERE id = $1 AND organization_id = $2`,
		deviceID, orgID,
	).Scan(&device.ID, &device.ThingName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrDeviceNotFound
	}
	if err != nil {
		return nil, err
	}
	return &device, nil
}

func (r *PostgresRepository) QueryTelemetry(ctx context.Context, orgID, deviceID string, filter QueryFilter) ([]Point, int, error) {
	where := []string{"device_id = $1", "organization_id = $2"}
	args := []any{deviceID, orgID}
	if filter.From != nil {
		args = append(args, *filter.From)
		where = append(where, fmt.Sprintf("occurred_at >= $%d", len(args)))
	}
	if filter.To != nil {
		args = append(args, *filter.To)
		where = append(where, fmt.Sprintf("occurred_at <= $%d", len(args)))
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM device_telemetry WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (filter.Page - 1) * filter.PageSize
	args = append(args, filter.PageSize, offset)
	query := fmt.Sprintf(`
SELECT id, event_id::text, boot_id::text, sequence, occurred_at, received_at,
       COALESCE(temperature_c, 0)::float8,
       COALESCE(humidity_pct, 0)::float8,
       COALESCE(vibration_mm_s, 0)::float8,
       COALESCE(voltage_v, 0)::float8,
       COALESCE(operating_state, '')
FROM device_telemetry
WHERE %s
ORDER BY occurred_at DESC, id DESC
LIMIT $%d OFFSET $%d`, whereSQL, len(args)-1, len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]Point, 0, filter.PageSize)
	for rows.Next() {
		var p Point
		if err := rows.Scan(
			&p.ID, &p.EventID, &p.BootID, &p.Sequence, &p.OccurredAt, &p.ReceivedAt,
			&p.TemperatureC, &p.HumidityPct, &p.VibrationMmS, &p.VoltageV, &p.OperatingState,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
