CREATE TABLE organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    code TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    display_name TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL
);

CREATE TABLE user_roles (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, role_id)
);

CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_sessions_user_id ON sessions (user_id);
CREATE INDEX idx_sessions_expires_at ON sessions (expires_at);

INSERT INTO organizations (name, code)
VALUES ('演示组织', 'demo')
ON CONFLICT (code) DO NOTHING;

INSERT INTO roles (code, name)
VALUES
    ('admin', '平台管理员'),
    ('operator', '设备运维人员'),
    ('viewer', '只读观察者')
ON CONFLICT (code) DO NOTHING;

INSERT INTO users (organization_id, username, password_hash, display_name)
SELECT o.id, 'admin', '$2a$10$iZQI42OzBmMVNINMM1PM0.ytEazJNXVh.J5v5eC5dzrTASSM/nS0C', '演示管理员'
FROM organizations o
WHERE o.code = 'demo'
ON CONFLICT (username) DO NOTHING;

INSERT INTO users (organization_id, username, password_hash, display_name)
SELECT o.id, 'operator', '$2a$10$HnOS0gCwv2pTz7fuAX7rmeY/hgmKNoq6qeIoXFymodpVUnaHU5ZUW', '演示运维'
FROM organizations o
WHERE o.code = 'demo'
ON CONFLICT (username) DO NOTHING;

INSERT INTO users (organization_id, username, password_hash, display_name)
SELECT o.id, 'viewer', '$2a$10$esQP1oqyHyTzIKIvd9XkJuaOqVpN9OxP43.EOAtWdYR37hcqZ6PpG', '演示观察者'
FROM organizations o
WHERE o.code = 'demo'
ON CONFLICT (username) DO NOTHING;

INSERT INTO user_roles (user_id, role_id)
SELECT u.id, r.id
FROM users u
JOIN roles r ON r.code = 'admin'
WHERE u.username = 'admin'
ON CONFLICT DO NOTHING;

INSERT INTO user_roles (user_id, role_id)
SELECT u.id, r.id
FROM users u
JOIN roles r ON r.code = 'operator'
WHERE u.username = 'operator'
ON CONFLICT DO NOTHING;

INSERT INTO user_roles (user_id, role_id)
SELECT u.id, r.id
FROM users u
JOIN roles r ON r.code = 'viewer'
WHERE u.username = 'viewer'
ON CONFLICT DO NOTHING;
