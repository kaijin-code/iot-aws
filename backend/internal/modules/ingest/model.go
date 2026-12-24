package ingest

import (
	"context"
	"errors"
	"time"
)

var ErrDeviceNotFound = errors.New("device not found")

type Device struct {
	ID             string
	OrganizationID string
}

type TelemetryRecord struct {
	OrganizationID string
	DeviceID       string
	EventID        string
	BootID         string
	Sequence       int64
	OccurredAt     time.Time
	TemperatureC   float64
	HumidityPct    float64
	VibrationMmS   float64
	VoltageV       float64
	OperatingState string
	RawPayload     []byte
}

type EventRecord struct {
	OrganizationID string
	DeviceID       string
	EventID        string
	EventType      string
	Severity       string
	OccurredAt     time.Time
	RawPayload     []byte
}

type ConfigAck struct {
	EventID       string
	ConfigJobID   string
	Revision      int64
	ShadowVersion int64
	Status        string
	ErrorCode     string
	ErrorMessage  string
}

type Store interface {
	FindDeviceByThingName(ctx context.Context, thingName string) (*Device, error)
	InsertTelemetry(ctx context.Context, rec TelemetryRecord) (inserted bool, err error)
	InsertEvent(ctx context.Context, rec EventRecord) (inserted bool, err error)
	HandleConfigAck(ctx context.Context, device *Device, ack ConfigAck) (outcome Outcome, reason string, err error)
	TouchHeartbeat(ctx context.Context, deviceID string) error
	UpdateConnectionStatus(ctx context.Context, device *Device, status string, eventTime time.Time) (changed bool, err error)
}
