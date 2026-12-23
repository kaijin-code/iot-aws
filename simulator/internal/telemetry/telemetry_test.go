package telemetry

import (
	"encoding/json"
	"regexp"
	"testing"
	"time"
)

var uuidV4Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestGeneratorNext(t *testing.T) {
	fixed := time.Date(2026, 12, 23, 6, 0, 0, 0, time.UTC)
	gen, err := newGeneratorWith(func() time.Time { return fixed })
	if err != nil {
		t.Fatalf("new generator: %v", err)
	}
	if !uuidV4Pattern.MatchString(gen.BootID()) {
		t.Fatalf("boot id is not a uuid: %q", gen.BootID())
	}

	seenEvents := map[string]bool{}
	for i := int64(1); i <= 5; i++ {
		p, err := gen.Next()
		if err != nil {
			t.Fatalf("next: %v", err)
		}
		if p.SchemaVersion != 1 {
			t.Errorf("schemaVersion = %d", p.SchemaVersion)
		}
		if p.BootID != gen.BootID() {
			t.Errorf("bootId changed: %q", p.BootID)
		}
		if p.Sequence != i {
			t.Errorf("sequence = %d, want %d", p.Sequence, i)
		}
		if !uuidV4Pattern.MatchString(p.EventID) || seenEvents[p.EventID] {
			t.Errorf("invalid or duplicate eventId: %q", p.EventID)
		}
		seenEvents[p.EventID] = true
		if p.DeviceTime != "2026-12-23T06:00:00Z" {
			t.Errorf("deviceTime = %q", p.DeviceTime)
		}
		if _, err := time.Parse(time.RFC3339, p.DeviceTime); err != nil {
			t.Errorf("deviceTime not RFC3339: %v", err)
		}
		if p.Metrics.TemperatureC < 40 || p.Metrics.TemperatureC > 80 {
			t.Errorf("temperature out of range: %v", p.Metrics.TemperatureC)
		}
		if p.Metrics.HumidityPct < 35 || p.Metrics.HumidityPct > 70 {
			t.Errorf("humidity out of range: %v", p.Metrics.HumidityPct)
		}
		if p.Metrics.VibrationMmS < 0.5 || p.Metrics.VibrationMmS > 5.0 {
			t.Errorf("vibration out of range: %v", p.Metrics.VibrationMmS)
		}
		if p.Metrics.VoltageV < 215 || p.Metrics.VoltageV > 225 {
			t.Errorf("voltage out of range: %v", p.Metrics.VoltageV)
		}
		if p.Status.OperatingState != "running" {
			t.Errorf("operatingState = %q", p.Status.OperatingState)
		}
	}
}

func TestPayloadMarshalsWithinLimit(t *testing.T) {
	gen, err := NewGenerator()
	if err != nil {
		t.Fatal(err)
	}
	p, err := gen.Next()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > 5*1024 {
		t.Errorf("payload too large: %d bytes", len(data))
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("payload is not valid JSON: %v", err)
	}
	for _, key := range []string{"schemaVersion", "eventId", "bootId", "sequence", "deviceTime", "metrics", "status"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("missing key %s", key)
		}
	}
}
