package telemetry

import (
	"context"
	"errors"
	"time"
)

var ErrDeviceNotFound = errors.New("device not found")

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

type Point struct {
	ID             int64     `json:"id"`
	EventID        string    `json:"eventId"`
	BootID         string    `json:"bootId"`
	Sequence       int64     `json:"sequence"`
	OccurredAt     time.Time `json:"occurredAt"`
	ReceivedAt     time.Time `json:"receivedAt"`
	TemperatureC   float64   `json:"temperatureC"`
	HumidityPct    float64   `json:"humidityPct"`
	VibrationMmS   float64   `json:"vibrationMmS"`
	VoltageV       float64   `json:"voltageV"`
	OperatingState string    `json:"operatingState"`
}

type QueryFilter struct {
	From     *time.Time
	To       *time.Time
	Page     int
	PageSize int
}

type QueryResult struct {
	Items    []Point `json:"items"`
	Page     int     `json:"page"`
	PageSize int     `json:"pageSize"`
	Total    int     `json:"total"`
}

type DeviceInfo struct {
	ID        string
	ThingName string
}

type Repository interface {
	GetDevice(ctx context.Context, orgID, deviceID string) (*DeviceInfo, error)
	QueryTelemetry(ctx context.Context, orgID, deviceID string, filter QueryFilter) ([]Point, int, error)
}
