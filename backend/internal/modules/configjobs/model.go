package configjobs

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

var (
	ErrJobNotFound    = errors.New("config job not found")
	ErrDeviceNotFound = errors.New("device not found")
	ErrDeviceDisabled = errors.New("device is disabled")
)

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

type DesiredConfig struct {
	SchemaVersion       int     `json:"schemaVersion"`
	Revision            int64   `json:"revision"`
	SamplingIntervalSec int     `json:"samplingIntervalSec"`
	TemperatureHighC    float64 `json:"temperatureHighC"`
	VibrationHighMmS    float64 `json:"vibrationHighMmS"`
	OperatingMode       string  `json:"operatingMode"`
}

type DesiredInput struct {
	SamplingIntervalSec *int     `json:"samplingIntervalSec"`
	TemperatureHighC    *float64 `json:"temperatureHighC"`
	VibrationHighMmS    *float64 `json:"vibrationHighMmS"`
	OperatingMode       *string  `json:"operatingMode"`
}

func ValidateInput(in DesiredInput) (DesiredConfig, error) {
	if in.SamplingIntervalSec == nil {
		return DesiredConfig{}, &ValidationError{Field: "samplingIntervalSec", Message: "samplingIntervalSec 必填"}
	}
	if *in.SamplingIntervalSec < 5 || *in.SamplingIntervalSec > 3600 {
		return DesiredConfig{}, &ValidationError{Field: "samplingIntervalSec", Message: "samplingIntervalSec 取值范围 5～3600"}
	}
	if in.TemperatureHighC == nil {
		return DesiredConfig{}, &ValidationError{Field: "temperatureHighC", Message: "temperatureHighC 必填"}
	}
	if *in.TemperatureHighC < 0 || *in.TemperatureHighC > 150 {
		return DesiredConfig{}, &ValidationError{Field: "temperatureHighC", Message: "temperatureHighC 取值范围 0～150"}
	}
	if in.VibrationHighMmS == nil {
		return DesiredConfig{}, &ValidationError{Field: "vibrationHighMmS", Message: "vibrationHighMmS 必填"}
	}
	if *in.VibrationHighMmS < 0 || *in.VibrationHighMmS > 50 {
		return DesiredConfig{}, &ValidationError{Field: "vibrationHighMmS", Message: "vibrationHighMmS 取值范围 0～50"}
	}
	if in.OperatingMode == nil {
		return DesiredConfig{}, &ValidationError{Field: "operatingMode", Message: "operatingMode 必填"}
	}
	switch *in.OperatingMode {
	case "normal", "eco", "maintenance":
	default:
		return DesiredConfig{}, &ValidationError{Field: "operatingMode", Message: "operatingMode 只能是 normal、eco 或 maintenance"}
	}

	return DesiredConfig{
		SchemaVersion:       1,
		SamplingIntervalSec: *in.SamplingIntervalSec,
		TemperatureHighC:    *in.TemperatureHighC,
		VibrationHighMmS:    *in.VibrationHighMmS,
		OperatingMode:       *in.OperatingMode,
	}, nil
}

type ConfigJob struct {
	ID             string          `json:"id"`
	OrganizationID string          `json:"organizationId"`
	DeviceID       string          `json:"deviceId"`
	Revision       int64           `json:"revision"`
	DesiredConfig  json.RawMessage `json:"desiredConfig"`
	Status         string          `json:"status"`
	ShadowVersion  *int64          `json:"shadowVersion"`
	RequestedBy    *string         `json:"requestedBy"`
	ErrorCode      *string         `json:"errorCode"`
	ErrorMessage   *string         `json:"errorMessage"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
	CompletedAt    *time.Time      `json:"completedAt"`
	SentAt         *time.Time      `json:"sentAt"`
}

type ListFilter struct {
	Page     int
	PageSize int
	DeviceID string
	Status   string
}

type ListResult struct {
	Items    []ConfigJob `json:"items"`
	Page     int         `json:"page"`
	PageSize int         `json:"pageSize"`
	Total    int         `json:"total"`
}

type DeviceInfo struct {
	ID        string
	ThingName string
	Status    string
}

type Repository interface {
	GetDevice(ctx context.Context, orgID, deviceID string) (*DeviceInfo, error)
	CreateJob(ctx context.Context, orgID, deviceID, requestedBy string, cfg DesiredConfig) (*ConfigJob, error)
	GetJob(ctx context.Context, orgID, jobID string) (*ConfigJob, error)
	ListJobs(ctx context.Context, orgID string, filter ListFilter) ([]ConfigJob, int, error)
}
