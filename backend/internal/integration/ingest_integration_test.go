package integration

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/kaijin-code/iot-aws/backend/internal/modules/ingest"
	"github.com/kaijin-code/iot-aws/backend/internal/modules/presence"
)

func TestTelemetryIdempotency(t *testing.T) {
	env := setupTestDB(t)
	deviceID := env.seedDevice(t, "ef-int-001", "INT-001")
	store := ingest.NewPostgresStore(env.pool)
	ctx := context.Background()

	base := ingest.TelemetryRecord{
		OrganizationID: env.orgID,
		DeviceID:       deviceID,
		EventID:        "11111111-1111-4111-8111-111111111111",
		BootID:         "22222222-2222-4222-8222-222222222222",
		Sequence:       1,
		OccurredAt:     time.Now().UTC().Truncate(time.Second),
		TemperatureC:   50.5,
		HumidityPct:    40,
		VibrationMmS:   1.2,
		VoltageV:       220,
		OperatingState: "running",
		RawPayload:     []byte(`{"test":1}`),
	}

	inserted, err := store.InsertTelemetry(ctx, base)
	if err != nil || !inserted {
		t.Fatalf("first insert: inserted=%v err=%v", inserted, err)
	}
	inserted, err = store.InsertTelemetry(ctx, base)
	if err != nil || inserted {
		t.Fatalf("duplicate eventId: inserted=%v err=%v, want false/nil", inserted, err)
	}

	sameSeq := base
	sameSeq.EventID = "33333333-3333-4333-8333-333333333333"
	inserted, err = store.InsertTelemetry(ctx, sameSeq)
	if err != nil || inserted {
		t.Fatalf("same bootId+sequence: inserted=%v err=%v, want false/nil", inserted, err)
	}

	next := base
	next.EventID = "44444444-4444-4444-8444-444444444444"
	next.Sequence = 2
	inserted, err = store.InsertTelemetry(ctx, next)
	if err != nil || !inserted {
		t.Fatalf("next sequence: inserted=%v err=%v, want true/nil", inserted, err)
	}

	var count int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM device_telemetry WHERE device_id = $1`, deviceID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Errorf("telemetry rows = %d, want 2", count)
	}
}

func TestEventIdempotency(t *testing.T) {
	env := setupTestDB(t)
	deviceID := env.seedDevice(t, "ef-int-002", "INT-002")
	store := ingest.NewPostgresStore(env.pool)
	ctx := context.Background()

	rec := ingest.EventRecord{
		OrganizationID: env.orgID,
		DeviceID:       deviceID,
		EventID:        "55555555-5555-4555-8555-555555555555",
		EventType:      "DEVICE_ERROR",
		Severity:       "WARNING",
		OccurredAt:     time.Now().UTC().Truncate(time.Second),
		RawPayload:     []byte(`{"eventType":"DEVICE_ERROR"}`),
	}
	inserted, err := store.InsertEvent(ctx, rec)
	if err != nil || !inserted {
		t.Fatalf("first insert: inserted=%v err=%v", inserted, err)
	}
	inserted, err = store.InsertEvent(ctx, rec)
	if err != nil || inserted {
		t.Fatalf("duplicate insert: inserted=%v err=%v, want false/nil", inserted, err)
	}

	var count int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM device_events WHERE device_id = $1`, deviceID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("event rows = %d, want 1", count)
	}
}

func seedConfigJob(t *testing.T, env *testEnv, deviceID string, revision int64, status string, shadowVersion any) string {
	t.Helper()
	var id string
	err := env.pool.QueryRow(context.Background(), `
INSERT INTO config_jobs (organization_id, device_id, revision, desired_config, status, shadow_version)
VALUES ($1, $2, $3, '{}'::jsonb, $4, $5)
RETURNING id::text`, env.orgID, deviceID, revision, status, shadowVersion).Scan(&id)
	if err != nil {
		t.Fatalf("seed config job: %v", err)
	}
	return id
}

func TestHandleConfigAckMatchingAndStale(t *testing.T) {
	env := setupTestDB(t)
	deviceID := env.seedDevice(t, "ef-int-003", "INT-003")
	store := ingest.NewPostgresStore(env.pool)
	ctx := context.Background()
	device := &ingest.Device{ID: deviceID, OrganizationID: env.orgID}

	jobID := seedConfigJob(t, env, deviceID, 1, "SENT", int64(5))

	// revision mismatch is ignored
	outcome, _, err := store.HandleConfigAck(ctx, device, ingest.ConfigAck{
		EventID: "e1", Revision: 2, ShadowVersion: 5, Status: "APPLIED",
	})
	if err != nil || outcome != ingest.OutcomeIgnored {
		t.Fatalf("revision mismatch: outcome=%q err=%v", outcome, err)
	}

	// shadowVersion mismatch is ignored
	outcome, _, err = store.HandleConfigAck(ctx, device, ingest.ConfigAck{
		EventID: "e2", Revision: 1, ShadowVersion: 99, Status: "APPLIED",
	})
	if err != nil || outcome != ingest.OutcomeIgnored {
		t.Fatalf("shadowVersion mismatch: outcome=%q err=%v", outcome, err)
	}

	// configJobId mismatch is ignored
	outcome, _, err = store.HandleConfigAck(ctx, device, ingest.ConfigAck{
		EventID: "e3", ConfigJobID: "99999999-9999-4999-8999-999999999999", Revision: 1, ShadowVersion: 5, Status: "APPLIED",
	})
	if err != nil || outcome != ingest.OutcomeIgnored {
		t.Fatalf("job id mismatch: outcome=%q err=%v", outcome, err)
	}

	var status string
	if err := env.pool.QueryRow(ctx, `SELECT status FROM config_jobs WHERE id = $1`, jobID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "SENT" {
		t.Fatalf("job status changed by stale ACKs: %q", status)
	}

	// matching ACK applies
	outcome, _, err = store.HandleConfigAck(ctx, device, ingest.ConfigAck{
		EventID: "e4", ConfigJobID: jobID, Revision: 1, ShadowVersion: 5, Status: "APPLIED",
	})
	if err != nil || outcome != ingest.OutcomeApplied {
		t.Fatalf("matching ack: outcome=%q err=%v", outcome, err)
	}
	var completedAt *time.Time
	if err := env.pool.QueryRow(ctx, `SELECT status, completed_at FROM config_jobs WHERE id = $1`, jobID).Scan(&status, &completedAt); err != nil {
		t.Fatal(err)
	}
	if status != "APPLIED" || completedAt == nil {
		t.Errorf("job after ack: status=%q completedAt=%v", status, completedAt)
	}

	// duplicate ACK is ignored
	outcome, _, err = store.HandleConfigAck(ctx, device, ingest.ConfigAck{
		EventID: "e5", Revision: 1, ShadowVersion: 5, Status: "APPLIED",
	})
	if err != nil || outcome != ingest.OutcomeIgnored {
		t.Fatalf("duplicate ack: outcome=%q err=%v", outcome, err)
	}

	// FAILED ACK stores error fields
	failedJob := seedConfigJob(t, env, deviceID, 2, "SENT", int64(6))
	outcome, _, err = store.HandleConfigAck(ctx, device, ingest.ConfigAck{
		EventID: "e6", Revision: 2, ShadowVersion: 6, Status: "FAILED", ErrorCode: "INVALID_CONFIG", ErrorMessage: "bad range",
	})
	if err != nil || outcome != ingest.OutcomeApplied {
		t.Fatalf("failed ack: outcome=%q err=%v", outcome, err)
	}
	var errorCode, errorMessage *string
	if err := env.pool.QueryRow(ctx, `SELECT status, error_code, error_message FROM config_jobs WHERE id = $1`, failedJob).Scan(&status, &errorCode, &errorMessage); err != nil {
		t.Fatal(err)
	}
	if status != "FAILED" || errorCode == nil || *errorCode != "INVALID_CONFIG" || errorMessage == nil || *errorMessage != "bad range" {
		t.Errorf("failed job fields: status=%q errorCode=%v errorMessage=%v", status, errorCode, errorMessage)
	}
}

func TestHeartbeatAndConnectionStatusOrdering(t *testing.T) {
	env := setupTestDB(t)
	deviceID := env.seedDevice(t, "ef-int-004", "INT-004")
	store := ingest.NewPostgresStore(env.pool)
	ctx := context.Background()
	device := &ingest.Device{ID: deviceID, OrganizationID: env.orgID}

	if err := store.TouchHeartbeat(ctx, deviceID); err != nil {
		t.Fatalf("touch heartbeat: %v", err)
	}
	var lastSeen *time.Time
	if err := env.pool.QueryRow(ctx, `SELECT last_seen_at FROM devices WHERE id = $1`, deviceID).Scan(&lastSeen); err != nil {
		t.Fatal(err)
	}
	if lastSeen == nil {
		t.Fatal("last_seen_at not set by TouchHeartbeat")
	}

	t1 := time.Now().UTC().Truncate(time.Second)
	changed, err := store.UpdateConnectionStatus(ctx, device, "ONLINE", t1)
	if err != nil || !changed {
		t.Fatalf("connected event: changed=%v err=%v", changed, err)
	}
	// older disconnected event must not override newer connected event
	changed, err = store.UpdateConnectionStatus(ctx, device, "OFFLINE", t1.Add(-time.Minute))
	if err != nil || changed {
		t.Fatalf("stale disconnected event: changed=%v err=%v, want false", changed, err)
	}
	var status string
	if err := env.pool.QueryRow(ctx, `SELECT connection_status FROM devices WHERE id = $1`, deviceID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "ONLINE" {
		t.Errorf("status after stale event = %q, want ONLINE", status)
	}

	// newer disconnected event overrides
	changed, err = store.UpdateConnectionStatus(ctx, device, "OFFLINE", t1.Add(time.Minute))
	if err != nil || !changed {
		t.Fatalf("newer disconnected event: changed=%v err=%v", changed, err)
	}
	if err := env.pool.QueryRow(ctx, `SELECT connection_status FROM devices WHERE id = $1`, deviceID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "OFFLINE" {
		t.Errorf("status after newer event = %q, want OFFLINE", status)
	}
}

func TestPresenceWatcher(t *testing.T) {
	env := setupTestDB(t)
	ctx := context.Background()

	staleID := env.seedDevice(t, "ef-int-w1", "INT-W1")
	freshID := env.seedDevice(t, "ef-int-w2", "INT-W2")
	reviveID := env.seedDevice(t, "ef-int-w3", "INT-W3")
	disconnectWinsID := env.seedDevice(t, "ef-int-w4", "INT-W4")

	// stale ONLINE device: no heartbeat for 1h -> OFFLINE
	if _, err := env.pool.Exec(ctx, `UPDATE devices SET connection_status='ONLINE', connection_event_time=now()-interval '1 hour', last_seen_at=now()-interval '1 hour' WHERE id=$1`, staleID); err != nil {
		t.Fatal(err)
	}
	// healthy ONLINE device: fresh heartbeat -> stays ONLINE
	if _, err := env.pool.Exec(ctx, `UPDATE devices SET connection_status='ONLINE', connection_event_time=now()-interval '1 hour', last_seen_at=now() WHERE id=$1`, freshID); err != nil {
		t.Fatal(err)
	}
	// OFFLINE device with fresh heartbeat newer than event -> revived ONLINE
	if _, err := env.pool.Exec(ctx, `UPDATE devices SET connection_status='OFFLINE', connection_event_time=now()-interval '1 hour', last_seen_at=now() WHERE id=$1`, reviveID); err != nil {
		t.Fatal(err)
	}
	// OFFLINE device with heartbeat older than disconnect event -> stays OFFLINE
	if _, err := env.pool.Exec(ctx, `UPDATE devices SET connection_status='OFFLINE', connection_event_time=now(), last_seen_at=now()-interval '1 minute' WHERE id=$1`, disconnectWinsID); err != nil {
		t.Fatal(err)
	}

	watcher := presence.NewWatcher(env.pool, 5*time.Minute, time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := watcher.Scan(ctx); err != nil {
		t.Fatalf("watcher scan: %v", err)
	}

	expect := map[string]string{
		staleID:          "OFFLINE",
		freshID:          "ONLINE",
		reviveID:         "ONLINE",
		disconnectWinsID: "OFFLINE",
	}
	for id, want := range expect {
		var status string
		if err := env.pool.QueryRow(ctx, `SELECT connection_status FROM devices WHERE id = $1`, id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != want {
			t.Errorf("device %s status = %q, want %q", id, status, want)
		}
	}
}
