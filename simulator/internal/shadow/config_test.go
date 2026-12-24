package shadow

import (
	"encoding/json"
	"testing"
	"time"
)

const fullPatch = `{"schemaVersion":1,"revision":2,"samplingIntervalSec":30,"temperatureHighC":75,"vibrationHighMmS":3.5,"operatingMode":"normal"}`

func TestMergeConfig(t *testing.T) {
	cfg, err := MergeConfig(nil, json.RawMessage(fullPatch))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Revision != 2 || cfg.SamplingIntervalSec != 30 || cfg.TemperatureHighC != 75 || cfg.VibrationHighMmS != 3.5 || cfg.OperatingMode != "normal" {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	// partial delta patch merges over the previously applied config
	cfg2, err := MergeConfig(cfg, json.RawMessage(`{"revision":3,"temperatureHighC":70}`))
	if err != nil {
		t.Fatalf("partial merge error: %v", err)
	}
	if cfg2.Revision != 3 || cfg2.TemperatureHighC != 70 || cfg2.SamplingIntervalSec != 30 || cfg2.OperatingMode != "normal" {
		t.Errorf("partial merge wrong: %+v", cfg2)
	}

	// incomplete initial config is rejected
	if _, err := MergeConfig(nil, json.RawMessage(`{"revision":1,"temperatureHighC":70}`)); err == nil {
		t.Error("expected error for incomplete initial config")
	}

	// out-of-range value rejected
	if _, err := MergeConfig(cfg, json.RawMessage(`{"revision":4,"samplingIntervalSec":1}`)); err == nil {
		t.Error("expected error for out-of-range samplingIntervalSec")
	}
	if _, err := MergeConfig(cfg, json.RawMessage(`{"revision":4,"operatingMode":"turbo"}`)); err == nil {
		t.Error("expected error for invalid operatingMode")
	}
}

func TestParseDocumentAndDelta(t *testing.T) {
	docPayload := `{"state":{"desired":{"config":` + fullPatch + `},"reported":{"config":{}}},"version":7}`
	doc, err := ParseDocument([]byte(docPayload))
	if err != nil {
		t.Fatalf("parse document: %v", err)
	}
	if doc.Version != 7 || doc.State.Desired == nil || len(doc.State.Desired.Config) == 0 {
		t.Fatalf("unexpected document: %+v", doc)
	}

	deltaPayload := `{"version":8,"state":{"config":{"revision":3,"temperatureHighC":70}},"metadata":{}}`
	delta, err := ParseDelta([]byte(deltaPayload))
	if err != nil {
		t.Fatalf("parse delta: %v", err)
	}
	if delta.Version != 8 || ExtractRevision(delta.State.Config) != 3 {
		t.Fatalf("unexpected delta: %+v", delta)
	}
}

func TestBuildPayloads(t *testing.T) {
	cfg := Config{SchemaVersion: 1, Revision: 2, SamplingIntervalSec: 30, TemperatureHighC: 75, VibrationHighMmS: 3.5, OperatingMode: "normal"}
	appliedAt := time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC)

	reported, err := BuildReportedUpdate(cfg, appliedAt, 120)
	if err != nil {
		t.Fatal(err)
	}
	var rep map[string]any
	if err := json.Unmarshal(reported, &rep); err != nil {
		t.Fatal(err)
	}
	state := rep["state"].(map[string]any)
	reportedState := state["reported"].(map[string]any)
	apply := reportedState["configApply"].(map[string]any)
	if apply["appliedRevision"].(float64) != 2 || apply["status"] != "applied" {
		t.Errorf("unexpected configApply: %+v", apply)
	}

	ack, err := BuildACKPayload("event-1", "APPLIED", 2, 7, appliedAt, "", "")
	if err != nil {
		t.Fatal(err)
	}
	var ackMap map[string]any
	if err := json.Unmarshal(ack, &ackMap); err != nil {
		t.Fatal(err)
	}
	if ackMap["status"] != "APPLIED" || ackMap["revision"].(float64) != 2 || ackMap["shadowVersion"].(float64) != 7 {
		t.Errorf("unexpected ack: %+v", ackMap)
	}
	if _, has := ackMap["configJobId"]; has {
		t.Error("configJobId must be omitted when not provided")
	}

	failed, err := BuildACKPayload("event-2", "FAILED", 2, 7, time.Time{}, "INVALID_CONFIG", "bad")
	if err != nil {
		t.Fatal(err)
	}
	var failMap map[string]any
	if err := json.Unmarshal(failed, &failMap); err != nil {
		t.Fatal(err)
	}
	if failMap["errorCode"] != "INVALID_CONFIG" || failMap["errorMessage"] != "bad" {
		t.Errorf("unexpected failed ack: %+v", failMap)
	}
	if _, has := failMap["appliedAt"]; has {
		t.Error("appliedAt should be omitted for failed ack")
	}
}
