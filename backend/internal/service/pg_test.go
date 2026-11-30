//go:build pgintegration

package service_test

// Runs every service test against Postgres instead of the in-memory store:
//
//	TEST_DATABASE_URL=postgres://user:pass@localhost/sched_test?sslmode=disable \
//	  go test -tags pgintegration ./internal/service/
//
// The database's public schema is wiped before each test.

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/anchor54/scheduling-app/backend/internal/store"
	"github.com/anchor54/scheduling-app/backend/internal/store/pgstore"
)

func init() {
	newStore = func(t *testing.T) store.Store {
		url := os.Getenv("TEST_DATABASE_URL")
		if url == "" {
			t.Skip("TEST_DATABASE_URL not set")
		}
		db, err := sql.Open("pgx", url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		ctx := context.Background()
		if _, err := db.ExecContext(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
			t.Fatal(err)
		}
		if err := pgstore.Migrate(ctx, db); err != nil {
			t.Fatal(err)
		}
		return pgstore.New(db)
	}
}
