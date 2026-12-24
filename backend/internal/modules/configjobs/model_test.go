package configjobs

import "testing"

func intPtr(v int) *int           { return &v }
func floatPtr(v float64) *float64 { return &v }
func strPtr(v string) *string     { return &v }

func validInput() DesiredInput {
	return DesiredInput{
		SamplingIntervalSec: intPtr(30),
		TemperatureHighC:    floatPtr(75),
		VibrationHighMmS:    floatPtr(3.5),
		OperatingMode:       strPtr("normal"),
	}
}

func TestValidateInputValid(t *testing.T) {
	cfg, err := ValidateInput(validInput())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.SchemaVersion != 1 || cfg.SamplingIntervalSec != 30 || cfg.TemperatureHighC != 75 ||
		cfg.VibrationHighMmS != 3.5 || cfg.OperatingMode != "normal" {
		t.Errorf("unexpected config: %+v", cfg)
	}
}

func TestValidateInputInvalid(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*DesiredInput)
	}{
		{"missing sampling", func(in *DesiredInput) { in.SamplingIntervalSec = nil }},
		{"sampling too low", func(in *DesiredInput) { in.SamplingIntervalSec = intPtr(4) }},
		{"sampling too high", func(in *DesiredInput) { in.SamplingIntervalSec = intPtr(3601) }},
		{"missing temperature", func(in *DesiredInput) { in.TemperatureHighC = nil }},
		{"temperature too low", func(in *DesiredInput) { in.TemperatureHighC = floatPtr(-1) }},
		{"temperature too high", func(in *DesiredInput) { in.TemperatureHighC = floatPtr(151) }},
		{"missing vibration", func(in *DesiredInput) { in.VibrationHighMmS = nil }},
		{"vibration too high", func(in *DesiredInput) { in.VibrationHighMmS = floatPtr(50.1) }},
		{"missing mode", func(in *DesiredInput) { in.OperatingMode = nil }},
		{"bad mode", func(in *DesiredInput) { in.OperatingMode = strPtr("turbo") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := validInput()
			tc.mutate(&in)
			if _, err := ValidateInput(in); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}
