package presence

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Watcher struct {
	pool     *pgxpool.Pool
	timeout  time.Duration
	interval time.Duration
	logger   *slog.Logger
}

func NewWatcher(pool *pgxpool.Pool, timeout, interval time.Duration, logger *slog.Logger) *Watcher {
	if timeout <= 0 {
		timeout = 180 * time.Second
	}
	if interval <= 0 {
		interval = 10 * time.Second
	}
	return &Watcher{pool: pool, timeout: timeout, interval: interval, logger: logger}
}

func (w *Watcher) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		if err := w.Scan(ctx); err != nil && ctx.Err() == nil {
			w.logger.Error("connection scan failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *Watcher) Scan(ctx context.Context) error {
	cutoff := time.Now().Add(-w.timeout)
	if err := w.markOnlineFromHeartbeat(ctx, cutoff); err != nil {
		return err
	}
	return w.markOfflineOnTimeout(ctx, cutoff)
}

func (w *Watcher) markOnlineFromHeartbeat(ctx context.Context, cutoff time.Time) error {
	rows, err := w.pool.Query(ctx, `
UPDATE devices
SET connection_status = 'ONLINE', updated_at = now()
WHERE connection_status <> 'ONLINE'
  AND last_seen_at IS NOT NULL
  AND last_seen_at >= $1
  AND (connection_event_time IS NULL OR last_seen_at > connection_event_time)
RETURNING thing_name`, cutoff)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var thingName string
		if err := rows.Scan(&thingName); err != nil {
			return err
		}
		w.logger.Info("device marked ONLINE by heartbeat", "thing_name", thingName)
	}
	return rows.Err()
}

func (w *Watcher) markOfflineOnTimeout(ctx context.Context, cutoff time.Time) error {
	rows, err := w.pool.Query(ctx, `
UPDATE devices
SET connection_status = 'OFFLINE', updated_at = now()
WHERE connection_status = 'ONLINE'
  AND GREATEST(
        COALESCE(last_seen_at, TO_TIMESTAMP(0)),
        COALESCE(connection_event_time, TO_TIMESTAMP(0))
      ) < $1
RETURNING thing_name`, cutoff)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var thingName string
		if err := rows.Scan(&thingName); err != nil {
			return err
		}
		w.logger.Warn("device marked OFFLINE by heartbeat timeout", "thing_name", thingName)
	}
	return rows.Err()
}
