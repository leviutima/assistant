package postgrestest

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"assistant/internal/postgres"
)

const standard = "postgresql://assistant:assistant@localhost:5435/assistant_test"

func Open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	address := os.Getenv("ASSISTANT_TEST_DATABASE_URL")
	if address == "" {
		address = standard
	}
	ctx := context.Background()
	pool, err := postgres.Open(ctx, address)
	if err != nil {
		t.Fatalf("start the database with docker compose up -d --wait: %v", err)
	}
	t.Cleanup(pool.Close)
	if name := pool.Config().ConnConfig.Database; !strings.HasSuffix(name, "_test") {
		t.Fatalf("refusing to test against the database %q: its name must end in _test", name)
	}
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE services CASCADE`); err != nil {
		t.Fatal(err)
	}
	return pool
}
