ALTER TABLE devices
    DROP COLUMN IF EXISTS connection_event_time,
    DROP COLUMN IF EXISTS last_connected_at,
    DROP COLUMN IF EXISTS last_seen_at;
