CREATE TABLE device_telemetry (
    id BIGSERIAL PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id),
    device_id UUID NOT NULL REFERENCES devices(id),
    event_id UUID NOT NULL,
    boot_id UUID NOT NULL,
    sequence BIGINT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    temperature_c NUMERIC(8,2),
    humidity_pct NUMERIC(8,2),
    vibration_mm_s NUMERIC(8,3),
    voltage_v NUMERIC(8,2),
    operating_state VARCHAR(32),
    raw_payload JSONB,
    CONSTRAINT uq_telemetry_event UNIQUE (device_id, event_id),
    CONSTRAINT uq_telemetry_sequence UNIQUE (device_id, boot_id, sequence)
);

CREATE INDEX idx_telemetry_device_time ON device_telemetry (device_id, occurred_at DESC);
CREATE INDEX idx_telemetry_org_time ON device_telemetry (organization_id, occurred_at DESC);

CREATE TABLE device_events (
    id BIGSERIAL PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id),
    device_id UUID NOT NULL REFERENCES devices(id),
    event_id UUID NOT NULL,
    event_type VARCHAR(64) NOT NULL,
    severity VARCHAR(16) NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    payload JSONB NOT NULL,
    CONSTRAINT uq_device_events_event UNIQUE (device_id, event_id)
);

CREATE INDEX idx_device_events_device_time ON device_events (device_id, occurred_at DESC);
