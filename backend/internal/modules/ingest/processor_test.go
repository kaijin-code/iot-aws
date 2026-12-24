package ingest

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeStore struct {
	devices      map[string]*Device
	deviceErr    error
	telemetry    []TelemetryRecord
	events       []EventRecord
	telemetryDup bool
	eventDup     bool
	insertErr    error
	eventInsErr  error
	ackOutcome   Outcome
	ackReason    string
	ackErr       error
	lastAck      *ConfigAck
	touchCount   int
	connCalls    int
	lastStatus   string
	lastEventAt  time.Time
	connStale    bool
}

func (f *fakeStore) TouchHeartbeat(_ context.Context, _ string) error {
	f.touchCount++
	return nil
}

func (f *fakeStore) UpdateConnectionStatus(_ context.Context, _ *Device, status string, eventTime time.Time) (bool, error) {
	f.connCalls++
	f.lastStatus = status
	f.lastEventAt = eventTime
	if f.connStale {
		return false, nil
	}
	return true, nil
}

func (f *fakeStore) HandleConfigAck(_ context.Context, _ *Device, ack ConfigAck) (Outcome, string, error) {
	f.lastAck = &ack
	if f.ackErr != nil {
		return "", "", f.ackErr
	}
	if f.ackOutcome != "" {
		return f.ackOutcome, f.ackReason, nil
	}
	return OutcomeApplied, "", nil
}

func (f *fakeStore) FindDeviceByThingName(_ context.Context, thingName string) (*Device, error) {
	if f.deviceErr != nil {
		return nil, f.deviceErr
	}
	d, ok := f.devices[thingName]
	if !ok {
		return nil, ErrDeviceNotFound
	}
	cp := *d
	return &cp, nil
}

func (f *fakeStore) InsertTelemetry(_ context.Context, rec TelemetryRecord) (bool, error) {
	if f.insertErr != nil {
		return false, f.insertErr
	}
	f.telemetry = append(f.telemetry, rec)
	return !f.telemetryDup, nil
}

func (f *fakeStore) InsertEvent(_ context.Context, rec EventRecord) (bool, error) {
	if f.eventInsErr != nil {
		return false, f.eventInsErr
	}
	f.events = append(f.events, rec)
	return !f.eventDup, nil
}

func newFakeStore() *fakeStore {
	return &fakeStore{devices: map[string]*Device{
		"ef-sim-temp-001": {ID: "dev-1", OrganizationID: "org-1"},
	}}
}

const validTelemetryBody = `{"schemaVersion":1,"eventId":"11111111-1111-4111-8111-111111111111","bootId":"22222222-2222-4222-8222-222222222222","sequence":1,"deviceTime":"2026-12-23T06:00:00Z","metrics":{"temperatureC":65.5,"humidityPct":45.2,"vibrationMmS":1.5,"voltageV":220.5},"status":{"operatingState":"running"},"thingName":"ef-sim-temp-001","messageType":"telemetry"}`

const validEventBody = `{"schemaVersion":1,"eventId":"33333333-3333-4333-8333-333333333333","eventType":"DEVICE_ERROR","severity":"WARNING","deviceTime":"2026-12-23T06:10:00Z","details":{"errorCode":"SENSOR_TIMEOUT","message":"Temperature sensor response timeout"},"thingName":"ef-sim-temp-001","messageType":"event"}`

func TestProcessTelemetryInserted(t *testing.T) {
	store := newFakeStore()
	res, err := NewProcessor(store).Process(context.Background(), validTelemetryBody)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != OutcomeInserted || res.EventID != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(store.telemetry) != 1 {
		t.Fatalf("telemetry inserts = %d", len(store.telemetry))
	}
	rec := store.telemetry[0]
	if rec.DeviceID != "dev-1" || rec.OrganizationID != "org-1" {
		t.Errorf("device mapping wrong: %+v", rec)
	}
	if rec.Sequence != 1 || rec.TemperatureC != 65.5 || rec.HumidityPct != 45.2 || rec.VibrationMmS != 1.5 || rec.VoltageV != 220.5 || rec.OperatingState != "running" {
		t.Errorf("record fields wrong: %+v", rec)
	}
	wantTime := time.Date(2026, 12, 23, 6, 0, 0, 0, time.UTC)
	if !rec.OccurredAt.Equal(wantTime) {
		t.Errorf("occurredAt = %v, want %v", rec.OccurredAt, wantTime)
	}
	if string(rec.RawPayload) != validTelemetryBody {
		t.Error("raw payload should preserve original body")
	}
}

func TestProcessTelemetryDuplicate(t *testing.T) {
	store := newFakeStore()
	store.telemetryDup = true
	res, err := NewProcessor(store).Process(context.Background(), validTelemetryBody)
	if err != nil {
		t.Fatalf("duplicate should not error: %v", err)
	}
	if res.Outcome != OutcomeDuplicate {
		t.Fatalf("outcome = %q, want duplicate", res.Outcome)
	}
}

func TestProcessTelemetryInvalid(t *testing.T) {
	cases := map[string]string{
		"invalid json":        `{"broken":`,
		"missing messageType": `{"thingName":"ef-sim-temp-001"}`,
		"missing thingName":   `{"messageType":"telemetry"}`,
		"bad schemaVersion":   `{"schemaVersion":2,"eventId":"11111111-1111-4111-8111-111111111111","bootId":"22222222-2222-4222-8222-222222222222","sequence":1,"deviceTime":"2026-12-23T06:00:00Z","metrics":{"temperatureC":65.5,"humidityPct":45.2,"vibrationMmS":1.5,"voltageV":220.5},"status":{"operatingState":"running"},"thingName":"ef-sim-temp-001","messageType":"telemetry"}`,
		"bad eventId":         `{"schemaVersion":1,"eventId":"not-a-uuid","bootId":"22222222-2222-4222-8222-222222222222","sequence":1,"deviceTime":"2026-12-23T06:00:00Z","metrics":{"temperatureC":65.5,"humidityPct":45.2,"vibrationMmS":1.5,"voltageV":220.5},"status":{"operatingState":"running"},"thingName":"ef-sim-temp-001","messageType":"telemetry"}`,
		"missing metrics":     `{"schemaVersion":1,"eventId":"11111111-1111-4111-8111-111111111111","bootId":"22222222-2222-4222-8222-222222222222","sequence":1,"deviceTime":"2026-12-23T06:00:00Z","metrics":{"temperatureC":65.5},"status":{"operatingState":"running"},"thingName":"ef-sim-temp-001","messageType":"telemetry"}`,
		"unknown thingName":   `{"schemaVersion":1,"eventId":"11111111-1111-4111-8111-111111111111","bootId":"22222222-2222-4222-8222-222222222222","sequence":1,"deviceTime":"2026-12-23T06:00:00Z","metrics":{"temperatureC":65.5,"humidityPct":45.2,"vibrationMmS":1.5,"voltageV":220.5},"status":{"operatingState":"running"},"thingName":"ef-sim-unknown","messageType":"telemetry"}`,
		"unsupported type":    `{"thingName":"ef-sim-temp-001","messageType":"config-ack"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			store := newFakeStore()
			res, err := NewProcessor(store).Process(context.Background(), body)
			if err != nil {
				t.Fatalf("invalid message should not return error: %v", err)
			}
			if res.Outcome != OutcomeInvalid {
				t.Fatalf("outcome = %q, want invalid", res.Outcome)
			}
			if len(store.telemetry) != 0 {
				t.Error("invalid message must not be inserted")
			}
		})
	}
}

func TestProcessEventInsertedAndDuplicate(t *testing.T) {
	store := newFakeStore()
	proc := NewProcessor(store)

	res, err := proc.Process(context.Background(), validEventBody)
	if err != nil || res.Outcome != OutcomeInserted {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if len(store.events) != 1 {
		t.Fatalf("events = %d", len(store.events))
	}
	ev := store.events[0]
	if ev.EventType != "DEVICE_ERROR" || ev.Severity != "WARNING" || ev.DeviceID != "dev-1" {
		t.Errorf("unexpected event record: %+v", ev)
	}

	store.eventDup = true
	res, err = proc.Process(context.Background(), validEventBody)
	if err != nil || res.Outcome != OutcomeDuplicate {
		t.Fatalf("duplicate event: res=%+v err=%v", res, err)
	}
}

func TestProcessInvalidEvent(t *testing.T) {
	body := `{"schemaVersion":1,"eventId":"33333333-3333-4333-8333-333333333333","eventType":"","severity":"WARNING","deviceTime":"2026-12-23T06:10:00Z","thingName":"ef-sim-temp-001","messageType":"event"}`
	res, err := NewProcessor(newFakeStore()).Process(context.Background(), body)
	if err != nil || res.Outcome != OutcomeInvalid {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestProcessStoreErrorsAreTransient(t *testing.T) {
	store := newFakeStore()
	store.insertErr = errors.New("db down")
	_, err := NewProcessor(store).Process(context.Background(), validTelemetryBody)
	if err == nil {
		t.Fatal("store error should be returned so message is retried")
	}

	store = newFakeStore()
	store.deviceErr = errors.New("db down")
	_, err = NewProcessor(store).Process(context.Background(), validTelemetryBody)
	if err == nil {
		t.Fatal("device lookup error should be returned so message is retried")
	}
}

const validAckBody = `{"schemaVersion":1,"eventId":"44444444-4444-4444-8444-444444444444","revision":2,"shadowVersion":5,"status":"APPLIED","appliedAt":"2026-12-24T02:00:00Z","thingName":"ef-sim-temp-001","messageType":"config-ack"}`

func TestProcessConfigAckApplied(t *testing.T) {
	store := newFakeStore()
	res, err := NewProcessor(store).Process(context.Background(), validAckBody)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != OutcomeApplied {
		t.Fatalf("outcome = %q, want applied", res.Outcome)
	}
	if store.lastAck == nil {
		t.Fatal("ack handler not called")
	}
	ack := store.lastAck
	if ack.Revision != 2 || ack.ShadowVersion != 5 || ack.Status != "APPLIED" {
		t.Errorf("unexpected ack: %+v", ack)
	}
}

func TestProcessConfigAckIgnored(t *testing.T) {
	store := newFakeStore()
	store.ackOutcome = OutcomeIgnored
	store.ackReason = "revision mismatch"
	res, err := NewProcessor(store).Process(context.Background(), validAckBody)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != OutcomeIgnored || res.Reason != "revision mismatch" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestProcessConfigAckInvalid(t *testing.T) {
	cases := map[string]string{
		"failed without error": `{"schemaVersion":1,"eventId":"44444444-4444-4444-8444-444444444444","revision":2,"shadowVersion":5,"status":"FAILED","thingName":"ef-sim-temp-001","messageType":"config-ack"}`,
		"bad status":           `{"schemaVersion":1,"eventId":"44444444-4444-4444-8444-444444444444","revision":2,"shadowVersion":5,"status":"DONE","thingName":"ef-sim-temp-001","messageType":"config-ack"}`,
		"zero revision":        `{"schemaVersion":1,"eventId":"44444444-4444-4444-8444-444444444444","revision":0,"shadowVersion":5,"status":"APPLIED","thingName":"ef-sim-temp-001","messageType":"config-ack"}`,
		"bad json":             `{"broken":`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			store := newFakeStore()
			res, err := NewProcessor(store).Process(context.Background(), body)
			if err != nil || res.Outcome != OutcomeInvalid {
				t.Fatalf("res=%+v err=%v", res, err)
			}
			if store.lastAck != nil {
				t.Error("ack handler should not be called for invalid ack")
			}
		})
	}
}

func TestProcessLifecycle(t *testing.T) {
	store := newFakeStore()
	proc := NewProcessor(store)

	connected := `{"clientId":"ef-sim-temp-001","eventType":"connected","timestamp":1797920000123,"thingName":"ef-sim-temp-001","messageType":"lifecycle"}`
	res, err := proc.Process(context.Background(), connected)
	if err != nil || res.Outcome != OutcomeApplied {
		t.Fatalf("connected: res=%+v err=%v", res, err)
	}
	if store.lastStatus != "ONLINE" || store.connCalls != 1 {
		t.Fatalf("status=%q calls=%d", store.lastStatus, store.connCalls)
	}
	if !store.lastEventAt.Equal(time.UnixMilli(1797920000123).UTC()) {
		t.Errorf("eventTime = %v", store.lastEventAt)
	}
	if store.touchCount != 0 {
		t.Error("lifecycle event must not count as device heartbeat")
	}

	disconnected := `{"clientId":"ef-sim-temp-001","eventType":"disconnected","timestamp":1797920060456,"thingName":"ef-sim-temp-001","messageType":"lifecycle"}`
	res, err = proc.Process(context.Background(), disconnected)
	if err != nil || res.Outcome != OutcomeApplied || store.lastStatus != "OFFLINE" {
		t.Fatalf("disconnected: res=%+v err=%v status=%q", res, err, store.lastStatus)
	}

	staleStore := newFakeStore()
	staleStore.connStale = true
	res, err = NewProcessor(staleStore).Process(context.Background(), connected)
	if err != nil || res.Outcome != OutcomeIgnored || res.Reason != "stale lifecycle event" {
		t.Fatalf("stale: res=%+v err=%v", res, err)
	}

	badStore := newFakeStore()
	bad := `{"eventType":"heartbeat","timestamp":1,"thingName":"ef-sim-temp-001","messageType":"lifecycle"}`
	res, err = NewProcessor(badStore).Process(context.Background(), bad)
	if err != nil || res.Outcome != OutcomeInvalid || badStore.connCalls != 0 {
		t.Fatalf("bad lifecycle: res=%+v err=%v calls=%d", res, err, badStore.connCalls)
	}
}

func TestHeartbeatTouchedOnValidMessages(t *testing.T) {
	store := newFakeStore()
	proc := NewProcessor(store)

	if _, err := proc.Process(context.Background(), validTelemetryBody); err != nil {
		t.Fatal(err)
	}
	if _, err := proc.Process(context.Background(), validEventBody); err != nil {
		t.Fatal(err)
	}
	if _, err := proc.Process(context.Background(), validAckBody); err != nil {
		t.Fatal(err)
	}
	if store.touchCount != 3 {
		t.Fatalf("touchCount = %d, want 3", store.touchCount)
	}

	if _, err := proc.Process(context.Background(), `{"thingName":"ef-sim-temp-001","messageType":"telemetry"}`); err != nil {
		t.Fatal(err)
	}
	if store.touchCount != 3 {
		t.Errorf("invalid message must not touch heartbeat, got %d", store.touchCount)
	}
}
