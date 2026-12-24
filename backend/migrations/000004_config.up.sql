CREATE TABLE config_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    device_id UUID NOT NULL REFERENCES devices(id),
    revision BIGINT NOT NULL,
    desired_config JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'PENDING',
    shadow_version BIGINT,
    requested_by UUID REFERENCES users(id),
    error_code TEXT,
    error_message TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ,
    CONSTRAINT uq_config_jobs_device_revision UNIQUE (device_id, revision),
    CONSTRAINT chk_config_jobs_status CHECK (status IN ('PENDING', 'SUBMITTING', 'SENT', 'APPLIED', 'FAILED', 'TIMED_OUT', 'CANCELLED'))
);

CREATE INDEX idx_config_jobs_device_created ON config_jobs (device_id, created_at DESC);
CREATE INDEX idx_config_jobs_org_created ON config_jobs (organization_id, created_at DESC);

CREATE TABLE outbox_events (
    id BIGSERIAL PRIMARY KEY,
    aggregate_type TEXT NOT NULL,
    aggregate_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    attempts INT NOT NULL DEFAULT 0,
    last_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ,
    CONSTRAINT chk_outbox_events_status CHECK (status IN ('pending', 'published', 'failed'))
);

CREATE INDEX idx_outbox_events_pending ON outbox_events (created_at) WHERE status = 'pending';

CREATE TABLE device_shadow_snapshots (
    id BIGSERIAL PRIMARY KEY,
    device_id UUID NOT NULL REFERENCES devices(id),
    shadow_name TEXT NOT NULL,
    shadow_version BIGINT NOT NULL,
    desired_state JSONB,
    reported_state JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_shadow_snapshots_device_created ON device_shadow_snapshots (device_id, created_at DESC);
