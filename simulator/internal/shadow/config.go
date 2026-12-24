package shadow

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type Config struct {
	SchemaVersion       int     `json:"schemaVersion"`
	Revision            int64   `json:"revision"`
	SamplingIntervalSec int     `json:"samplingIntervalSec"`
	TemperatureHighC    float64 `json:"temperatureHighC"`
	VibrationHighMmS    float64 `json:"vibrationHighMmS"`
	OperatingMode       string  `json:"operatingMode"`
}

type configPatch struct {
	SchemaVersion       *int     `json:"schemaVersion"`
	Revision            *int64   `json:"revision"`
	SamplingIntervalSec *int     `json:"samplingIntervalSec"`
	TemperatureHighC    *float64 `json:"temperatureHighC"`
	VibrationHighMmS    *float64 `json:"vibrationHighMmS"`
	OperatingMode       *string  `json:"operatingMode"`
}

func ValidateConfig(cfg Config) error {
	if cfg.SchemaVersion != 1 {
		return errors.New("unsupported schemaVersion")
	}
	if cfg.Revision <= 0 {
		return errors.New("revision must be positive")
	}
	if cfg.SamplingIntervalSec < 5 || cfg.SamplingIntervalSec > 3600 {
		return errors.New("samplingIntervalSec out of range 5-3600")
	}
	if cfg.TemperatureHighC < 0 || cfg.TemperatureHighC > 150 {
		return errors.New("temperatureHighC out of range 0-150")
	}
	if cfg.VibrationHighMmS < 0 || cfg.VibrationHighMmS > 50 {
		return errors.New("vibrationHighMmS out of range 0-50")
	}
	switch cfg.OperatingMode {
	case "normal", "eco", "maintenance":
	default:
		return errors.New("operatingMode must be normal, eco or maintenance")
	}
	return nil
}

func MergeConfig(base *Config, patch json.RawMessage) (*Config, error) {
	var p configPatch
	if err := json.Unmarshal(patch, &p); err != nil {
		return nil, fmt.Errorf("decode config patch: %w", err)
	}

	var merged Config
	if base != nil {
		merged = *base
	} else {
		merged = Config{SchemaVersion: 1}
		if p.Revision == nil || p.SamplingIntervalSec == nil || p.TemperatureHighC == nil ||
			p.VibrationHighMmS == nil || p.OperatingMode == nil {
			return nil, errors.New("incomplete config")
		}
	}
	if p.SchemaVersion != nil {
		merged.SchemaVersion = *p.SchemaVersion
	}
	if p.Revision != nil {
		merged.Revision = *p.Revision
	}
	if p.SamplingIntervalSec != nil {
		merged.SamplingIntervalSec = *p.SamplingIntervalSec
	}
	if p.TemperatureHighC != nil {
		merged.TemperatureHighC = *p.TemperatureHighC
	}
	if p.VibrationHighMmS != nil {
		merged.VibrationHighMmS = *p.VibrationHighMmS
	}
	if p.OperatingMode != nil {
		merged.OperatingMode = *p.OperatingMode
	}
	if err := ValidateConfig(merged); err != nil {
		return nil, err
	}
	return &merged, nil
}

func ExtractRevision(patch json.RawMessage) int64 {
	var p struct {
		Revision int64 `json:"revision"`
	}
	_ = json.Unmarshal(patch, &p)
	return p.Revision
}

type Document struct {
	Version int64 `json:"version"`
	State   struct {
		Desired *struct {
			Config json.RawMessage `json:"config"`
		} `json:"desired"`
	} `json:"state"`
}

func ParseDocument(payload []byte) (*Document, error) {
	var doc Document
	if err := json.Unmarshal(payload, &doc); err != nil {
		return nil, fmt.Errorf("decode shadow document: %w", err)
	}
	return &doc, nil
}

type Delta struct {
	Version int64 `json:"version"`
	State   struct {
		Config json.RawMessage `json:"config"`
	} `json:"state"`
}

func ParseDelta(payload []byte) (*Delta, error) {
	var delta Delta
	if err := json.Unmarshal(payload, &delta); err != nil {
		return nil, fmt.Errorf("decode shadow delta: %w", err)
	}
	return &delta, nil
}

func ParseVersion(payload []byte) int64 {
	var v struct {
		Version int64 `json:"version"`
	}
	_ = json.Unmarshal(payload, &v)
	return v.Version
}

func BuildReportedUpdate(cfg Config, appliedAt time.Time, uptimeSec int64) ([]byte, error) {
	payload := map[string]any{
		"state": map[string]any{
			"reported": map[string]any{
				"config": cfg,
				"runtime": map[string]any{
					"status":          "running",
					"firmwareVersion": "sim-0.1.0",
					"uptimeSec":       uptimeSec,
				},
				"configApply": map[string]any{
					"status":          "applied",
					"appliedRevision": cfg.Revision,
					"appliedAt":       appliedAt.UTC().Format(time.RFC3339),
				},
			},
		},
	}
	return json.Marshal(payload)
}

func BuildACKPayload(eventID, status string, revision, shadowVersion int64, appliedAt time.Time, errorCode, errorMessage string) ([]byte, error) {
	payload := map[string]any{
		"schemaVersion": 1,
		"eventId":       eventID,
		"revision":      revision,
		"shadowVersion": shadowVersion,
		"status":        status,
	}
	if !appliedAt.IsZero() {
		payload["appliedAt"] = appliedAt.UTC().Format(time.RFC3339)
	}
	if status == "FAILED" {
		payload["errorCode"] = errorCode
		payload["errorMessage"] = errorMessage
	}
	return json.Marshal(payload)
}
