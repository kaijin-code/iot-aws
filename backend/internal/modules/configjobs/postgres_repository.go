package configjobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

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
		`SELECT id::text, thing_name, status FROM devices WHERE id = $1 AND organization_id = $2`,
		deviceID, orgID,
	).Scan(&device.ID, &device.ThingName, &device.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrDeviceNotFound
	}
	if err != nil {
		return nil, err
	}
	return &device, nil
}

type outboxPayload struct {
	JobID          string        `json:"jobId"`
	OrganizationID string        `json:"organizationId"`
	DeviceID       string        `json:"deviceId"`
	ThingName      string        `json:"thingName"`
	Revision       int64         `json:"revision"`
	DesiredConfig  DesiredConfig `json:"desiredConfig"`
}

func (r *PostgresRepository) CreateJob(ctx context.Context, orgID, deviceID, requestedBy string, cfg DesiredConfig) (*ConfigJob, error) {
	if !uuidPattern.MatchString(deviceID) || !uuidPattern.MatchString(orgID) {
		return nil, ErrDeviceNotFound
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var thingName, deviceStatus string
	err = tx.QueryRow(ctx,
		`SELECT thing_name, status FROM devices WHERE id = $1 AND organization_id = $2 FOR UPDATE`,
		deviceID, orgID,
	).Scan(&thingName, &deviceStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrDeviceNotFound
	}
	if err != nil {
		return nil, err
	}
	if deviceStatus != "active" {
		return nil, ErrDeviceDisabled
	}

	if _, err := tx.Exec(ctx,
		`UPDATE config_jobs SET status = 'CANCELLED', updated_at = now(), completed_at = now()
		 WHERE device_id = $1 AND status IN ('PENDING', 'SUBMITTING', 'SENT')`,
		deviceID,
	); err != nil {
		return nil, err
	}

	var nextRevision int64
	if err := tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(revision), 0) + 1 FROM config_jobs WHERE device_id = $1`, deviceID,
	).Scan(&nextRevision); err != nil {
		return nil, err
	}
	cfg.Revision = nextRevision

	desiredJSON, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}

	var jobID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO config_jobs (organization_id, device_id, revision, desired_config, status, requested_by)
		 VALUES ($1, $2, $3, $4::jsonb, 'PENDING', $5)
		 RETURNING id::text`,
		orgID, deviceID, nextRevision, string(desiredJSON), requestedBy,
	).Scan(&jobID); err != nil {
		return nil, err
	}

	payload, err := json.Marshal(outboxPayload{
		JobID:          jobID,
		OrganizationID: orgID,
		DeviceID:       deviceID,
		ThingName:      thingName,
		Revision:       nextRevision,
		DesiredConfig:  cfg,
	})
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type, payload)
		 VALUES ('config_job', $1, 'config_job.submit', $2::jsonb)`,
		jobID, string(payload),
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetJob(ctx, orgID, jobID)
}

const jobColumns = `id::text, organization_id::text, device_id::text, revision, desired_config, status, shadow_version, requested_by::text, error_code, error_message, created_at, updated_at, completed_at, sent_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanJob(scanner rowScanner) (*ConfigJob, error) {
	var job ConfigJob
	var desiredRaw []byte
	var shadowVersion pgtype.Int8
	var requestedBy, errorCode, errorMessage pgtype.Text
	var completedAt, sentAt pgtype.Timestamptz

	err := scanner.Scan(
		&job.ID, &job.OrganizationID, &job.DeviceID, &job.Revision, &desiredRaw, &job.Status,
		&shadowVersion, &requestedBy, &errorCode, &errorMessage,
		&job.CreatedAt, &job.UpdatedAt, &completedAt, &sentAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrJobNotFound
	}
	if err != nil {
		return nil, err
	}

	job.DesiredConfig = json.RawMessage(desiredRaw)
	if shadowVersion.Valid {
		v := shadowVersion.Int64
		job.ShadowVersion = &v
	}
	if requestedBy.Valid {
		v := requestedBy.String
		job.RequestedBy = &v
	}
	if errorCode.Valid {
		v := errorCode.String
		job.ErrorCode = &v
	}
	if errorMessage.Valid {
		v := errorMessage.String
		job.ErrorMessage = &v
	}
	if completedAt.Valid {
		v := completedAt.Time
		job.CompletedAt = &v
	}
	if sentAt.Valid {
		v := sentAt.Time
		job.SentAt = &v
	}
	return &job, nil
}

func (r *PostgresRepository) GetJob(ctx context.Context, orgID, jobID string) (*ConfigJob, error) {
	if !uuidPattern.MatchString(jobID) || !uuidPattern.MatchString(orgID) {
		return nil, ErrJobNotFound
	}
	row := r.pool.QueryRow(ctx,
		`SELECT `+jobColumns+` FROM config_jobs WHERE id = $1 AND organization_id = $2`,
		jobID, orgID,
	)
	return scanJob(row)
}

func (r *PostgresRepository) ListJobs(ctx context.Context, orgID string, filter ListFilter) ([]ConfigJob, int, error) {
	where := []string{"organization_id = $1"}
	args := []any{orgID}
	if filter.DeviceID != "" {
		args = append(args, filter.DeviceID)
		where = append(where, fmt.Sprintf("device_id = $%d", len(args)))
	}
	if filter.Status != "" {
		args = append(args, filter.Status)
		where = append(where, fmt.Sprintf("status = $%d", len(args)))
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM config_jobs WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (filter.Page - 1) * filter.PageSize
	args = append(args, filter.PageSize, offset)
	query := fmt.Sprintf(
		"SELECT %s FROM config_jobs WHERE %s ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d",
		jobColumns, whereSQL, len(args)-1, len(args),
	)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]ConfigJob, 0, filter.PageSize)
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *job)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
