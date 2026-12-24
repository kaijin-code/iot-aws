package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kaijin-code/iot-aws/backend/internal/modules/ingest"
	"github.com/kaijin-code/iot-aws/backend/internal/modules/telemetry"
)

func TestTelemetryQueryHistory(t *testing.T) {
	env := setupTestDB(t)
	deviceID := env.seedDevice(t, "ef-int-q1", "INT-Q1")
	store := ingest.NewPostgresStore(env.pool)
	ctx := context.Background()

	t0 := time.Now().UTC().Truncate(time.Second).Add(-2 * time.Hour)
	bootID := "22222222-2222-4222-8222-222222222222"
	eventIDs := []string{
		"11111111-1111-4111-8111-111111111101",
		"11111111-1111-4111-8111-111111111102",
		"11111111-1111-4111-8111-111111111103",
	}
	for i := 0; i < 3; i++ {
		rec := ingest.TelemetryRecord{
			OrganizationID: env.orgID,
			DeviceID:       deviceID,
			EventID:        eventIDs[i],
			BootID:         bootID,
			Sequence:       int64(i + 1),
			OccurredAt:     t0.Add(time.Duration(i) * time.Minute),
			TemperatureC:   50 + float64(i),
			HumidityPct:    40,
			VibrationMmS:   1,
			VoltageV:       220,
			OperatingState: "running",
			RawPayload:     []byte(`{}`),
		}
		if _, err := store.InsertTelemetry(ctx, rec); err != nil {
			t.Fatalf("insert telemetry %d: %v", i, err)
		}
	}

	svc := telemetry.NewService(telemetry.NewPostgresRepository(env.pool))

	all, err := svc.List(ctx, env.orgID, deviceID, telemetry.QueryFilter{})
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if all.Total != 3 || len(all.Items) != 3 {
		t.Fatalf("all total=%d items=%d", all.Total, len(all.Items))
	}
	if !all.Items[0].OccurredAt.Equal(t0.Add(2*time.Minute)) || all.Items[0].Sequence != 3 {
		t.Errorf("first item should be newest: %+v", all.Items[0])
	}
	if all.Items[0].TemperatureC != 52 {
		t.Errorf("temperature = %v, want 52", all.Items[0].TemperatureC)
	}

	from := t0.Add(30 * time.Second)
	to := t0.Add(90 * time.Second)
	window, err := svc.List(ctx, env.orgID, deviceID, telemetry.QueryFilter{From: &from, To: &to})
	if err != nil {
		t.Fatalf("window list: %v", err)
	}
	if window.Total != 1 || len(window.Items) != 1 || window.Items[0].Sequence != 2 {
		t.Errorf("window result: %+v", window)
	}

	page, err := svc.List(ctx, env.orgID, deviceID, telemetry.QueryFilter{Page: 2, PageSize: 2})
	if err != nil {
		t.Fatalf("page list: %v", err)
	}
	if page.Total != 3 || len(page.Items) != 1 || page.Items[0].Sequence != 1 {
		t.Errorf("page 2 result: %+v", page)
	}

	_, err = svc.List(ctx, env.orgID, "00000000-0000-4000-8000-000000000000", telemetry.QueryFilter{})
	if !errors.Is(err, telemetry.ErrDeviceNotFound) {
		t.Fatalf("missing device err = %v, want ErrDeviceNotFound", err)
	}
}
