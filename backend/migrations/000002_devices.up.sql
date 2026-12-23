CREATE TABLE devices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    device_code TEXT NOT NULL,
    name TEXT NOT NULL,
    device_type TEXT NOT NULL,
    vendor TEXT NOT NULL DEFAULT '',
    model TEXT NOT NULL DEFAULT '',
    firmware_version TEXT NOT NULL DEFAULT '',
    thing_name TEXT NOT NULL,
    connection_status TEXT NOT NULL DEFAULT 'UNKNOWN',
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_devices_org_code UNIQUE (organization_id, device_code),
    CONSTRAINT uq_devices_thing_name UNIQUE (thing_name),
    CONSTRAINT chk_devices_connection_status CHECK (connection_status IN ('ONLINE', 'OFFLINE', 'UNKNOWN')),
    CONSTRAINT chk_devices_status CHECK (status IN ('active', 'disabled'))
);

CREATE INDEX idx_devices_org_created ON devices (organization_id, created_at DESC);
