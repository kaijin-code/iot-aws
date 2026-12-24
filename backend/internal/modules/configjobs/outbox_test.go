package configjobs

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"

	shadowclient "github.com/kaijin-code/iot-aws/backend/internal/platform/aws/shadow"
)

type fakeShadowUpdater struct {
	getDocs        []*shadowclient.Document
	getErrs        []error
	getCalls       int
	updateErrs     []error
	updateDocs     []*shadowclient.Document
	updatePayloads [][]byte
}

func (f *fakeShadowUpdater) GetThingShadow(_ context.Context, _, _ string) (*shadowclient.Document, error) {
	i := f.getCalls
	f.getCalls++
	if i < len(f.getErrs) && f.getErrs[i] != nil {
		return nil, f.getErrs[i]
	}
	if i < len(f.getDocs) {
		return f.getDocs[i], nil
	}
	if len(f.getDocs) > 0 {
		return f.getDocs[len(f.getDocs)-1], nil
	}
	return nil, shadowclient.ErrNotFound
}

func (f *fakeShadowUpdater) UpdateThingShadow(_ context.Context, _, _ string, payload []byte) (*shadowclient.Document, error) {
	i := len(f.updatePayloads)
	f.updatePayloads = append(f.updatePayloads, append([]byte(nil), payload...))
	if i < len(f.updateErrs) && f.updateErrs[i] != nil {
		return nil, f.updateErrs[i]
	}
	if i < len(f.updateDocs) && f.updateDocs[i] != nil {
		return f.updateDocs[i], nil
	}
	return &shadowclient.Document{Version: 1}, nil
}

func testOutboxPayload() outboxPayload {
	return outboxPayload{
		JobID:          "job-1",
		OrganizationID: "org-1",
		DeviceID:       "dev-1",
		ThingName:      "ef-sim-temp-001",
		Revision:       2,
		DesiredConfig: DesiredConfig{
			SchemaVersion:       1,
			Revision:            2,
			SamplingIntervalSec: 30,
			TemperatureHighC:    75,
			VibrationHighMmS:    3.5,
			OperatingMode:       "normal",
		},
	}
}

func TestUpdateShadowWithRetryOnVersionConflict(t *testing.T) {
	fake := &fakeShadowUpdater{
		getDocs:    []*shadowclient.Document{{Version: 5}, {Version: 6}},
		updateErrs: []error{shadowclient.ErrVersionConflict},
		updateDocs: []*shadowclient.Document{nil, {Version: 7}},
	}
	pub := NewPublisher(nil, fake, slog.New(slog.NewTextHandler(io.Discard, nil)))

	doc, err := pub.updateShadowWithRetry(context.Background(), testOutboxPayload())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Version != 7 {
		t.Fatalf("version = %d, want 7", doc.Version)
	}
	if len(fake.updatePayloads) != 2 {
		t.Fatalf("update calls = %d, want 2", len(fake.updatePayloads))
	}

	var first, second map[string]any
	if err := json.Unmarshal(fake.updatePayloads[0], &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(fake.updatePayloads[1], &second); err != nil {
		t.Fatal(err)
	}
	if first["version"].(float64) != 5 {
		t.Errorf("first attempt version = %v, want 5", first["version"])
	}
	if second["version"].(float64) != 6 {
		t.Errorf("second attempt version = %v, want 6", second["version"])
	}
	state := second["state"].(map[string]any)
	desired := state["desired"].(map[string]any)
	cfg := desired["config"].(map[string]any)
	if cfg["revision"].(float64) != 2 || cfg["samplingIntervalSec"].(float64) != 30 {
		t.Errorf("unexpected desired config: %+v", cfg)
	}
}

func TestUpdateShadowWithRetryCreatesWhenMissing(t *testing.T) {
	fake := &fakeShadowUpdater{
		getErrs:    []error{shadowclient.ErrNotFound},
		updateDocs: []*shadowclient.Document{{Version: 1}},
	}
	pub := NewPublisher(nil, fake, slog.New(slog.NewTextHandler(io.Discard, nil)))

	doc, err := pub.updateShadowWithRetry(context.Background(), testOutboxPayload())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Version != 1 || len(fake.updatePayloads) != 1 {
		t.Fatalf("doc=%+v updateCalls=%d", doc, len(fake.updatePayloads))
	}
	var payload map[string]any
	if err := json.Unmarshal(fake.updatePayloads[0], &payload); err != nil {
		t.Fatal(err)
	}
	if _, hasVersion := payload["version"]; hasVersion {
		t.Error("create-update must not send a version field")
	}
}
