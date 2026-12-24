package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Outcome string

const (
	OutcomeInserted  Outcome = "inserted"
	OutcomeDuplicate Outcome = "duplicate"
	OutcomeInvalid   Outcome = "invalid"
	OutcomeApplied   Outcome = "applied"
	OutcomeIgnored   Outcome = "ignored"
)

type ProcessResult struct {
	Outcome     Outcome
	MessageType string
	ThingName   string
	EventID     string
	Reason      string
}

type Processor struct {
	store Store
}

func NewProcessor(store Store) *Processor {
	return &Processor{store: store}
}

type envelope struct {
	MessageType string `json:"messageType"`
	ThingName   string `json:"thingName"`
}

func (p *Processor) Process(ctx context.Context, body string) (ProcessResult, error) {
	var env envelope
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		return ProcessResult{Outcome: OutcomeInvalid, Reason: "invalid json"}, nil
	}
	env.MessageType = strings.TrimSpace(env.MessageType)
	env.ThingName = strings.TrimSpace(env.ThingName)
	if env.MessageType == "" || env.ThingName == "" {
		return ProcessResult{
			Outcome:     OutcomeInvalid,
			MessageType: env.MessageType,
			ThingName:   env.ThingName,
			Reason:      "missing messageType or thingName",
		}, nil
	}

	switch env.MessageType {
	case "telemetry":
		return p.processTelemetry(ctx, env, body)
	case "event":
		return p.processEvent(ctx, env, body)
	case "config-ack":
		return p.processConfigAck(ctx, env, body)
	case "lifecycle":
		return p.processLifecycle(ctx, env, body)
	default:
		return ProcessResult{
			Outcome:     OutcomeInvalid,
			MessageType: env.MessageType,
			ThingName:   env.ThingName,
			Reason:      fmt.Sprintf("unsupported messageType %q", env.MessageType),
		}, nil
	}
}

type telemetryPayload struct {
	SchemaVersion int    `json:"schemaVersion"`
	EventID       string `json:"eventId"`
	BootID        string `json:"bootId"`
	Sequence      int64  `json:"sequence"`
	DeviceTime    string `json:"deviceTime"`
	Metrics       *struct {
		TemperatureC *float64 `json:"temperatureC"`
		HumidityPct  *float64 `json:"humidityPct"`
		VibrationMmS *float64 `json:"vibrationMmS"`
		VoltageV     *float64 `json:"voltageV"`
	} `json:"metrics"`
	Status *struct {
		OperatingState string `json:"operatingState"`
	} `json:"status"`
}

func validateTelemetry(p *telemetryPayload) string {
	if p.SchemaVersion != 1 {
		return "unsupported schemaVersion"
	}
	if !uuidPattern.MatchString(p.EventID) {
		return "invalid eventId"
	}
	if !uuidPattern.MatchString(p.BootID) {
		return "invalid bootId"
	}
	if p.Sequence <= 0 {
		return "sequence must be positive"
	}
	if _, err := time.Parse(time.RFC3339, p.DeviceTime); err != nil {
		return "invalid deviceTime"
	}
	if p.Metrics == nil ||
		p.Metrics.TemperatureC == nil ||
		p.Metrics.HumidityPct == nil ||
		p.Metrics.VibrationMmS == nil ||
		p.Metrics.VoltageV == nil {
		return "missing metrics field"
	}
	if p.Status == nil || strings.TrimSpace(p.Status.OperatingState) == "" {
		return "missing status.operatingState"
	}
	return ""
}

func (p *Processor) processTelemetry(ctx context.Context, env envelope, body string) (ProcessResult, error) {
	res := ProcessResult{MessageType: env.MessageType, ThingName: env.ThingName}

	var payload telemetryPayload
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		res.Outcome = OutcomeInvalid
		res.Reason = "invalid telemetry json"
		return res, nil
	}
	res.EventID = payload.EventID
	if reason := validateTelemetry(&payload); reason != "" {
		res.Outcome = OutcomeInvalid
		res.Reason = reason
		return res, nil
	}

	occurredAt, _ := time.Parse(time.RFC3339, payload.DeviceTime)
	device, err := p.store.FindDeviceByThingName(ctx, env.ThingName)
	if err != nil {
		if errors.Is(err, ErrDeviceNotFound) {
			res.Outcome = OutcomeInvalid
			res.Reason = "unknown thingName"
			return res, nil
		}
		return res, err
	}

	inserted, err := p.store.InsertTelemetry(ctx, TelemetryRecord{
		OrganizationID: device.OrganizationID,
		DeviceID:       device.ID,
		EventID:        payload.EventID,
		BootID:         payload.BootID,
		Sequence:       payload.Sequence,
		OccurredAt:     occurredAt,
		TemperatureC:   *payload.Metrics.TemperatureC,
		HumidityPct:    *payload.Metrics.HumidityPct,
		VibrationMmS:   *payload.Metrics.VibrationMmS,
		VoltageV:       *payload.Metrics.VoltageV,
		OperatingState: payload.Status.OperatingState,
		RawPayload:     []byte(body),
	})
	if err != nil {
		return res, err
	}
	if err := p.store.TouchHeartbeat(ctx, device.ID); err != nil {
		return res, err
	}
	if inserted {
		res.Outcome = OutcomeInserted
	} else {
		res.Outcome = OutcomeDuplicate
	}
	return res, nil
}

type eventPayload struct {
	SchemaVersion int             `json:"schemaVersion"`
	EventID       string          `json:"eventId"`
	EventType     string          `json:"eventType"`
	Severity      string          `json:"severity"`
	DeviceTime    string          `json:"deviceTime"`
	Details       json.RawMessage `json:"details"`
}

func validateEvent(p *eventPayload) string {
	if p.SchemaVersion != 1 {
		return "unsupported schemaVersion"
	}
	if !uuidPattern.MatchString(p.EventID) {
		return "invalid eventId"
	}
	if strings.TrimSpace(p.EventType) == "" || len(p.EventType) > 64 {
		return "invalid eventType"
	}
	if strings.TrimSpace(p.Severity) == "" || len(p.Severity) > 16 {
		return "invalid severity"
	}
	if _, err := time.Parse(time.RFC3339, p.DeviceTime); err != nil {
		return "invalid deviceTime"
	}
	return ""
}

func (p *Processor) processEvent(ctx context.Context, env envelope, body string) (ProcessResult, error) {
	res := ProcessResult{MessageType: env.MessageType, ThingName: env.ThingName}

	var payload eventPayload
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		res.Outcome = OutcomeInvalid
		res.Reason = "invalid event json"
		return res, nil
	}
	res.EventID = payload.EventID
	if reason := validateEvent(&payload); reason != "" {
		res.Outcome = OutcomeInvalid
		res.Reason = reason
		return res, nil
	}

	occurredAt, _ := time.Parse(time.RFC3339, payload.DeviceTime)
	device, err := p.store.FindDeviceByThingName(ctx, env.ThingName)
	if err != nil {
		if errors.Is(err, ErrDeviceNotFound) {
			res.Outcome = OutcomeInvalid
			res.Reason = "unknown thingName"
			return res, nil
		}
		return res, err
	}

	inserted, err := p.store.InsertEvent(ctx, EventRecord{
		OrganizationID: device.OrganizationID,
		DeviceID:       device.ID,
		EventID:        payload.EventID,
		EventType:      strings.TrimSpace(payload.EventType),
		Severity:       strings.TrimSpace(payload.Severity),
		OccurredAt:     occurredAt,
		RawPayload:     []byte(body),
	})
	if err != nil {
		return res, err
	}
	if err := p.store.TouchHeartbeat(ctx, device.ID); err != nil {
		return res, err
	}
	if inserted {
		res.Outcome = OutcomeInserted
	} else {
		res.Outcome = OutcomeDuplicate
	}
	return res, nil
}

type configAckPayload struct {
	SchemaVersion int    `json:"schemaVersion"`
	EventID       string `json:"eventId"`
	ConfigJobID   string `json:"configJobId"`
	Revision      int64  `json:"revision"`
	ShadowVersion int64  `json:"shadowVersion"`
	Status        string `json:"status"`
	AppliedAt     string `json:"appliedAt"`
	ErrorCode     string `json:"errorCode"`
	ErrorMessage  string `json:"errorMessage"`
}

func validateConfigAck(p *configAckPayload) string {
	if p.SchemaVersion != 1 {
		return "unsupported schemaVersion"
	}
	if !uuidPattern.MatchString(p.EventID) {
		return "invalid eventId"
	}
	if p.ConfigJobID != "" && !uuidPattern.MatchString(p.ConfigJobID) {
		return "invalid configJobId"
	}
	if p.Revision <= 0 {
		return "revision must be positive"
	}
	if p.ShadowVersion < 0 {
		return "invalid shadowVersion"
	}
	switch p.Status {
	case "APPLIED":
	case "FAILED":
		if strings.TrimSpace(p.ErrorCode) == "" || strings.TrimSpace(p.ErrorMessage) == "" {
			return "failed ACK requires errorCode and errorMessage"
		}
	default:
		return "status must be APPLIED or FAILED"
	}
	return ""
}

func (p *Processor) processConfigAck(ctx context.Context, env envelope, body string) (ProcessResult, error) {
	res := ProcessResult{MessageType: env.MessageType, ThingName: env.ThingName}

	var payload configAckPayload
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		res.Outcome = OutcomeInvalid
		res.Reason = "invalid config ack json"
		return res, nil
	}
	res.EventID = payload.EventID
	if reason := validateConfigAck(&payload); reason != "" {
		res.Outcome = OutcomeInvalid
		res.Reason = reason
		return res, nil
	}

	device, err := p.store.FindDeviceByThingName(ctx, env.ThingName)
	if err != nil {
		if errors.Is(err, ErrDeviceNotFound) {
			res.Outcome = OutcomeInvalid
			res.Reason = "unknown thingName"
			return res, nil
		}
		return res, err
	}

	outcome, reason, err := p.store.HandleConfigAck(ctx, device, ConfigAck{
		EventID:       payload.EventID,
		ConfigJobID:   payload.ConfigJobID,
		Revision:      payload.Revision,
		ShadowVersion: payload.ShadowVersion,
		Status:        payload.Status,
		ErrorCode:     strings.TrimSpace(payload.ErrorCode),
		ErrorMessage:  strings.TrimSpace(payload.ErrorMessage),
	})
	if err != nil {
		return res, err
	}
	if err := p.store.TouchHeartbeat(ctx, device.ID); err != nil {
		return res, err
	}
	res.Outcome = outcome
	res.Reason = reason
	return res, nil
}

type lifecyclePayload struct {
	ClientID          string `json:"clientId"`
	EventType         string `json:"eventType"`
	Timestamp         *int64 `json:"timestamp"`
	SessionIdentifier string `json:"sessionIdentifier"`
}

func (p *Processor) processLifecycle(ctx context.Context, env envelope, body string) (ProcessResult, error) {
	res := ProcessResult{MessageType: env.MessageType, ThingName: env.ThingName}

	var payload lifecyclePayload
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		res.Outcome = OutcomeInvalid
		res.Reason = "invalid lifecycle json"
		return res, nil
	}

	var status string
	switch strings.ToLower(strings.TrimSpace(payload.EventType)) {
	case "connected":
		status = "ONLINE"
	case "disconnected":
		status = "OFFLINE"
	default:
		res.Outcome = OutcomeInvalid
		res.Reason = "unsupported lifecycle eventType"
		return res, nil
	}

	eventTime := time.Now().UTC()
	if payload.Timestamp != nil && *payload.Timestamp > 0 {
		ts := *payload.Timestamp
		if ts >= 1_000_000_000_000 {
			eventTime = time.UnixMilli(ts).UTC()
		} else {
			eventTime = time.Unix(ts, 0).UTC()
		}
	}

	device, err := p.store.FindDeviceByThingName(ctx, env.ThingName)
	if err != nil {
		if errors.Is(err, ErrDeviceNotFound) {
			res.Outcome = OutcomeInvalid
			res.Reason = "unknown thingName"
			return res, nil
		}
		return res, err
	}

	changed, err := p.store.UpdateConnectionStatus(ctx, device, status, eventTime)
	if err != nil {
		return res, err
	}
	if changed {
		res.Outcome = OutcomeApplied
	} else {
		res.Outcome = OutcomeIgnored
		res.Reason = "stale lifecycle event"
	}
	return res, nil
}
