package telemetry

import (
	"crypto/rand"
	"fmt"
	"math"
	mathrand "math/rand/v2"
	"time"
)

type Metrics struct {
	TemperatureC float64 `json:"temperatureC"`
	HumidityPct  float64 `json:"humidityPct"`
	VibrationMmS float64 `json:"vibrationMmS"`
	VoltageV     float64 `json:"voltageV"`
}

type Status struct {
	OperatingState string `json:"operatingState"`
}

type Payload struct {
	SchemaVersion int     `json:"schemaVersion"`
	EventID       string  `json:"eventId"`
	BootID        string  `json:"bootId"`
	Sequence      int64   `json:"sequence"`
	DeviceTime    string  `json:"deviceTime"`
	Metrics       Metrics `json:"metrics"`
	Status        Status  `json:"status"`
}

type Generator struct {
	bootID   string
	sequence int64
	now      func() time.Time
}

func NewGenerator() (*Generator, error) {
	return newGeneratorWith(time.Now)
}

func newGeneratorWith(now func() time.Time) (*Generator, error) {
	bootID, err := newUUID()
	if err != nil {
		return nil, err
	}
	return &Generator{bootID: bootID, now: now}, nil
}

func (g *Generator) BootID() string { return g.bootID }

func NewEventID() (string, error) {
	return newUUID()
}

func (g *Generator) Next() (Payload, error) {
	eventID, err := newUUID()
	if err != nil {
		return Payload{}, err
	}
	g.sequence++
	return Payload{
		SchemaVersion: 1,
		EventID:       eventID,
		BootID:        g.bootID,
		Sequence:      g.sequence,
		DeviceTime:    g.now().UTC().Format(time.RFC3339),
		Metrics: Metrics{
			TemperatureC: round(40+mathrand.Float64()*40, 2),
			HumidityPct:  round(35+mathrand.Float64()*35, 2),
			VibrationMmS: round(0.5+mathrand.Float64()*4.5, 3),
			VoltageV:     round(215+mathrand.Float64()*10, 2),
		},
		Status: Status{OperatingState: "running"},
	}, nil
}

func round(v float64, decimals int) float64 {
	pow := math.Pow(10, float64(decimals))
	return math.Round(v*pow) / pow
}

func newUUID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate uuid: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
