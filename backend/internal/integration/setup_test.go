package integration

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kaijin-code/iot-aws/backend/migrations"
)

type testEnv struct {
	pool        *pgxpool.Pool
	orgID       string
	adminUserID string
}

func setupTestDB(t *testing.T) *testEnv {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}

	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, url)
	if err != nil {
		t.Fatalf("init migrate: %v", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
	_, _ = m.Close()

	env := &testEnv{pool: pool}
	if err := pool.QueryRow(ctx, `SELECT id::text FROM organizations WHERE code = 'demo'`).Scan(&env.orgID); err != nil {
		t.Fatalf("load demo org: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id::text FROM users WHERE username = 'admin'`).Scan(&env.adminUserID); err != nil {
		t.Fatalf("load admin user: %v", err)
	}
	return env
}

func (e *testEnv) seedDevice(t *testing.T, thingName, deviceCode string) string {
	t.Helper()
	var id string
	err := e.pool.QueryRow(context.Background(), `
INSERT INTO devices (organization_id, device_code, name, device_type, thing_name)
VALUES ($1, $2, $3, 'temperature-sensor', $4)
RETURNING id::text`, e.orgID, deviceCode, "测试设备 "+deviceCode, thingName).Scan(&id)
	if err != nil {
		t.Fatalf("seed device: %v", err)
	}
	return id
}
