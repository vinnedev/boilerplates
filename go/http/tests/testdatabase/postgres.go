package testdatabase

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/vinnedev/boilerplates/go/http/config"
	"github.com/vinnedev/boilerplates/go/http/lib"
)

const (
	image    = "postgres:18-alpine@sha256:0115267ab5a509022df9319c77be365cef335adb71556c75f60f5360ee247e71"
	Password = "integration-secret"
)

func Start(t *testing.T) string {
	t.Helper()

	url := StartEmpty(t)

	if err := lib.ApplyMigrations(t.Context(), Connect(t, url)); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	return url
}

func StartEmpty(t *testing.T) string {
	t.Helper()

	if testing.Short() {
		t.Skip("integration test: needs Docker")
	}

	ctx := t.Context()

	container, err := postgres.Run(ctx, image,
		postgres.WithDatabase("app"),
		postgres.WithUsername("app"),
		postgres.WithPassword(Password),
		postgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, container)

	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}

	url, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("postgres connection string: %v", err)
	}

	return url
}

func Connect(t *testing.T, url string) *pgxpool.Pool {
	t.Helper()

	pool, err := lib.OpenPool(t.Context(), url, Config(url))
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	return pool
}

func Config(url string) config.Database {
	return config.Database{
		URL:             url,
		ApplicationName: "integration-test",
		MaxConnections:  4,
		MinConnections:  0,
		ConnectTimeout:  10 * time.Second,
		MaxConnLifetime: time.Hour,
		MaxConnIdleTime: time.Minute,
	}
}
