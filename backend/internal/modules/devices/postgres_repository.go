package devices

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

const deviceColumns = `id::text, organization_id::text, device_code, name, device_type, vendor, model, firmware_version, thing_name, connection_status, status, created_at, updated_at`

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func scanDevice(row pgx.Row) (*Device, error) {
	var d Device
	err := row.Scan(
		&d.ID, &d.OrganizationID, &d.DeviceCode, &d.Name, &d.DeviceType,
		&d.Vendor, &d.Model, &d.FirmwareVersion, &d.ThingName,
		&d.ConnectionStatus, &d.Status, &d.CreatedAt, &d.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *PostgresRepository) List(ctx context.Context, orgID string, filter ListFilter) ([]Device, int, error) {
	where := []string{"organization_id = $1"}
	args := []any{orgID}

	addLike := func(column, value string) {
		args = append(args, "%"+escapeLike(value)+"%")
		where = append(where, fmt.Sprintf("%s ILIKE $%d ESCAPE '\\'", column, len(args)))
	}
	if filter.Code != "" {
		addLike("device_code", filter.Code)
	}
	if filter.Name != "" {
		addLike("name", filter.Name)
	}
	if filter.DeviceType != "" {
		args = append(args, filter.DeviceType)
		where = append(where, fmt.Sprintf("device_type = $%d", len(args)))
	}
	if filter.ConnectionStatus != "" {
		args = append(args, filter.ConnectionStatus)
		where = append(where, fmt.Sprintf("connection_status = $%d", len(args)))
	}

	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM devices WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (filter.Page - 1) * filter.PageSize
	args = append(args, filter.PageSize, offset)
	query := fmt.Sprintf(
		"SELECT %s FROM devices WHERE %s ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d",
		deviceColumns, whereSQL, len(args)-1, len(args),
	)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]Device, 0, filter.PageSize)
	for rows.Next() {
		var d Device
		if err := rows.Scan(
			&d.ID, &d.OrganizationID, &d.DeviceCode, &d.Name, &d.DeviceType,
			&d.Vendor, &d.Model, &d.FirmwareVersion, &d.ThingName,
			&d.ConnectionStatus, &d.Status, &d.CreatedAt, &d.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, orgID, id string) (*Device, error) {
	if !uuidPattern.MatchString(id) || !uuidPattern.MatchString(orgID) {
		return nil, ErrNotFound
	}
	row := r.pool.QueryRow(ctx,
		"SELECT "+deviceColumns+" FROM devices WHERE id = $1 AND organization_id = $2",
		id, orgID)
	return scanDevice(row)
}

func (r *PostgresRepository) Create(ctx context.Context, orgID string, in CreateInput) (*Device, error) {
	row := r.pool.QueryRow(ctx,
		`INSERT INTO devices (organization_id, device_code, name, device_type, vendor, model, firmware_version, thing_name)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 RETURNING `+deviceColumns,
		orgID, in.DeviceCode, in.Name, in.DeviceType, in.Vendor, in.Model, in.FirmwareVersion, in.ThingName)
	d, err := scanDevice(row)
	if err != nil {
		return nil, mapPgError(err)
	}
	return d, nil
}

func (r *PostgresRepository) Update(ctx context.Context, orgID string, d *Device) (*Device, error) {
	row := r.pool.QueryRow(ctx,
		`UPDATE devices
		 SET name = $1, device_type = $2, vendor = $3, model = $4, firmware_version = $5, updated_at = now()
		 WHERE id = $6 AND organization_id = $7
		 RETURNING `+deviceColumns,
		d.Name, d.DeviceType, d.Vendor, d.Model, d.FirmwareVersion, d.ID, orgID)
	return scanDevice(row)
}

func (r *PostgresRepository) Disable(ctx context.Context, orgID, id string) (*Device, error) {
	if !uuidPattern.MatchString(id) || !uuidPattern.MatchString(orgID) {
		return nil, ErrNotFound
	}
	row := r.pool.QueryRow(ctx,
		`UPDATE devices SET status = 'disabled', updated_at = now()
		 WHERE id = $1 AND organization_id = $2
		 RETURNING `+deviceColumns,
		id, orgID)
	return scanDevice(row)
}

func mapPgError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "uq_devices_org_code":
			return ErrDuplicateCode
		case "uq_devices_thing_name":
			return ErrDuplicateThingName
		}
	}
	return err
}

func escapeLike(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(s)
}
