package configjobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type TimeoutWatcher struct {
	pool     *pgxpool.Pool
	timeout  time.Duration
	interval time.Duration
	logger   *slog.Logger
}

func NewTimeoutWatcher(pool *pgxpool.Pool, timeout, interval time.Duration, logger *slog.Logger) *TimeoutWatcher {
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	if interval <= 0 {
		interval = 5 * time.Second
	}
	return &TimeoutWatcher{pool: pool, timeout: timeout, interval: interval, logger: logger}
}

func (w *TimeoutWatcher) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		if err := w.MarkExpired(ctx); err != nil && ctx.Err() == nil {
			w.logger.Error("config timeout scan failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type TimedOutJob struct {
	ID       string
	DeviceID string
	Revision int64
}

func (w *TimeoutWatcher) MarkExpired(ctx context.Context) error {
	cutoff := time.Now().Add(-w.timeout)
	rows, err := w.pool.Query(ctx, `
UPDATE config_jobs AS j
SET status = 'TIMED_OUT',
    error_code = 'ACK_TIMEOUT',
    error_message = 'device did not acknowledge configuration before deadline',
    completed_at = now(),
    updated_at = now()
FROM devices AS d
WHERE j.device_id = d.id
  AND j.status = 'SENT'
  AND j.sent_at IS NOT NULL
  AND j.sent_at <= $1
  AND d.connection_status = 'ONLINE'
RETURNING j.id::text, j.device_id::text, j.revision`, cutoff)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var job TimedOutJob
		if err := rows.Scan(&job.ID, &job.DeviceID, &job.Revision); err != nil {
			return err
		}
		w.logger.Warn("config job timed out",
			"job_id", job.ID, "device_id", job.DeviceID, "revision", job.Revision)
	}
	return rows.Err()
}
