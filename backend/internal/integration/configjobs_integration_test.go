package integration

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/kaijin-code/iot-aws/backend/internal/modules/configjobs"
	shadowclient "github.com/kaijin-code/iot-aws/backend/internal/platform/aws/shadow"
)

type staticShadowUpdater struct {
	updates     int
	lastPayload []byte
	doc         *shadowclient.Document
	err         error
}

func (f *staticShadowUpdater) GetThingShadow(context.Context, string, string) (*shadowclient.Document, error) {
	return nil, shadowclient.ErrNotFound
}

func (f *staticShadowUpdater) UpdateThingShadow(_ context.Context, _, _ string, payload []byte) (*shadowclient.Document, error) {
	f.updates++
	f.lastPayload = append([]byte(nil), payload...)
	if f.err != nil {
		return nil, f.err
	}
	return f.doc, nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func validDesired() configjobs.DesiredConfig {
	return configjobs.DesiredConfig{
		SchemaVersion:       1,
		SamplingIntervalSec: 30,
		TemperatureHighC:    75,
		VibrationHighMmS:    3.5,
		OperatingMode:       "normal",
	}
}

func TestCreateJobSupersedeOutboxAndPublisher(t *testing.T) {
	env := setupTestDB(t)
	deviceID := env.seedDevice(t, "ef-int-c1", "INT-C1")
	repo := configjobs.NewPostgresRepository(env.pool)
	ctx := context.Background()

	job1, err := repo.CreateJob(ctx, env.orgID, deviceID, env.adminUserID, validDesired())
	if err != nil {
		t.Fatalf("create job1: %v", err)
	}
	if job1.Revision != 1 || job1.Status != "PENDING" {
		t.Fatalf("job1 = %+v", job1)
	}

	job2, err := repo.CreateJob(ctx, env.orgID, deviceID, env.adminUserID, validDesired())
	if err != nil {
		t.Fatalf("create job2: %v", err)
	}
	if job2.Revision != 2 || job2.Status != "PENDING" {
		t.Fatalf("job2 = %+v", job2)
	}

	reloaded1, err := repo.GetJob(ctx, env.orgID, job1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded1.Status != "CANCELLED" {
		t.Errorf("superseded job1 status = %q, want CANCELLED", reloaded1.Status)
	}

	var pending int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE status = 'pending'`).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 2 {
		t.Fatalf("pending outbox events = %d, want 2", pending)
	}

	fake := &staticShadowUpdater{
		doc: &shadowclient.Document{Version: 7, State: map[string]json.RawMessage{}},
	}
	pub := configjobs.NewPublisher(env.pool, fake, discardLogger())
	if err := pub.ProcessPending(ctx); err != nil {
		t.Fatalf("process pending: %v", err)
	}
	if fake.updates != 1 {
		t.Fatalf("shadow update calls = %d, want 1 (cancelled job must be skipped)", fake.updates)
	}

	reloaded2, err := repo.GetJob(ctx, env.orgID, job2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded2.Status != "SENT" || reloaded2.ShadowVersion == nil || *reloaded2.ShadowVersion != 7 || reloaded2.SentAt == nil {
		t.Errorf("job2 after publish = %+v", reloaded2)
	}

	var payload struct {
		State struct {
			Desired struct {
				Config struct {
					Revision int64 `json:"revision"`
				} `json:"config"`
			} `json:"desired"`
		} `json:"state"`
	}
	if err := json.Unmarshal(fake.lastPayload, &payload); err != nil {
		t.Fatalf("decode shadow payload: %v", err)
	}
	if payload.State.Desired.Config.Revision != 2 {
		t.Errorf("shadow payload revision = %d, want 2", payload.State.Desired.Config.Revision)
	}

	var published, snapshots int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE status = 'published'`).Scan(&published); err != nil {
		t.Fatal(err)
	}
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM device_shadow_snapshots WHERE device_id = $1`, deviceID).Scan(&snapshots); err != nil {
		t.Fatal(err)
	}
	if published != 2 || snapshots != 1 {
		t.Errorf("published=%d snapshots=%d, want 2/1", published, snapshots)
	}

	all, total, err := repo.ListJobs(ctx, env.orgID, configjobs.ListFilter{Page: 1, PageSize: 10, DeviceID: deviceID})
	if err != nil || total != 2 || len(all) != 2 {
		t.Fatalf("list all: items=%d total=%d err=%v", len(all), total, err)
	}
	cancelled, total, err := repo.ListJobs(ctx, env.orgID, configjobs.ListFilter{Page: 1, PageSize: 10, DeviceID: deviceID, Status: "CANCELLED"})
	if err != nil || total != 1 || len(cancelled) != 1 || cancelled[0].ID != job1.ID {
		t.Fatalf("list cancelled: %+v total=%d err=%v", cancelled, total, err)
	}
}

func TestCreateJobErrors(t *testing.T) {
	env := setupTestDB(t)
	deviceID := env.seedDevice(t, "ef-int-c2", "INT-C2")
	repo := configjobs.NewPostgresRepository(env.pool)
	ctx := context.Background()

	_, err := repo.CreateJob(ctx, env.orgID, "00000000-0000-4000-8000-000000000000", env.adminUserID, validDesired())
	if !errors.Is(err, configjobs.ErrDeviceNotFound) {
		t.Fatalf("missing device err = %v, want ErrDeviceNotFound", err)
	}

	if _, err := env.pool.Exec(ctx, `UPDATE devices SET status = 'disabled' WHERE id = $1`, deviceID); err != nil {
		t.Fatal(err)
	}
	_, err = repo.CreateJob(ctx, env.orgID, deviceID, env.adminUserID, validDesired())
	if !errors.Is(err, configjobs.ErrDeviceDisabled) {
		t.Fatalf("disabled device err = %v, want ErrDeviceDisabled", err)
	}
}

func TestTimeoutWatcherMarkExpired(t *testing.T) {
	env := setupTestDB(t)
	ctx := context.Background()

	onlineID := env.seedDevice(t, "ef-int-t1", "INT-T1")
	offlineID := env.seedDevice(t, "ef-int-t2", "INT-T2")
	if _, err := env.pool.Exec(ctx, `UPDATE devices SET connection_status = 'ONLINE' WHERE id = $1`, onlineID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.pool.Exec(ctx, `UPDATE devices SET connection_status = 'OFFLINE' WHERE id = $1`, offlineID); err != nil {
		t.Fatal(err)
	}

	insertJob := func(deviceID string, revision int64, sentAgo time.Duration) string {
		t.Helper()
		var id string
		err := env.pool.QueryRow(ctx, `
INSERT INTO config_jobs (organization_id, device_id, revision, desired_config, status, shadow_version, sent_at)
VALUES ($1, $2, $3, '{}'::jsonb, 'SENT', 1, $4)
RETURNING id::text`, env.orgID, deviceID, revision, time.Now().Add(-sentAgo)).Scan(&id)
		if err != nil {
			t.Fatalf("insert job: %v", err)
		}
		return id
	}

	expiredID := insertJob(onlineID, 1, 10*time.Minute)
	freshID := insertJob(onlineID, 2, 0)
	offlineJobID := insertJob(offlineID, 1, 10*time.Minute)

	watcher := configjobs.NewTimeoutWatcher(env.pool, 5*time.Minute, time.Second, discardLogger())
	if err := watcher.MarkExpired(ctx); err != nil {
		t.Fatalf("mark expired: %v", err)
	}

	check := func(jobID, wantStatus string) (errorCode *string, completedAt *time.Time) {
		t.Helper()
		var status string
		err := env.pool.QueryRow(ctx, `SELECT status, error_code, completed_at FROM config_jobs WHERE id = $1`, jobID).Scan(&status, &errorCode, &completedAt)
		if err != nil {
			t.Fatal(err)
		}
		if status != wantStatus {
			t.Errorf("job %s status = %q, want %q", jobID, status, wantStatus)
		}
		return
	}

	code, completed := check(expiredID, "TIMED_OUT")
	if code == nil || *code != "ACK_TIMEOUT" || completed == nil {
		t.Errorf("expired job fields: code=%v completed=%v", code, completed)
	}
	check(freshID, "SENT")
	check(offlineJobID, "SENT")
}
