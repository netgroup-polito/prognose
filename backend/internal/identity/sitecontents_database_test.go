package identity_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"os"
	"testing"

	"github.com/netgroup-polito/prognose/backend/internal/identity"
	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
	"github.com/netgroup-polito/prognose/backend/migrations"
)

// Runs against a real Postgres; skipped when TEST_DATABASE_URL is unset. See
// internal/platform/postgres/migrate_database_test.go for how to start one.

func TestDatabaseARefusedRemovalLeavesThePersonsBookingsAlone(t *testing.T) {
	address := os.Getenv("TEST_DATABASE_URL")
	if address == "" {
		t.Skip("set TEST_DATABASE_URL to run this against a real database")
	}
	testContext := context.Background()

	server, err := postgres.Connect(testContext, address)
	if err != nil {
		t.Fatal(err)
	}
	var exists bool
	_ = server.QueryRow(testContext, `SELECT count(*) > 0 FROM pg_database WHERE datname = 'identity_test'`).Scan(&exists)
	if !exists {
		if _, err := server.Exec(testContext, `CREATE DATABASE identity_test`); err != nil {
			t.Fatal(err)
		}
	}
	server.Close()

	own, _ := url.Parse(address)
	own.Path = "/identity_test"
	pool, err := postgres.Connect(testContext, own.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(testContext, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	if _, err := postgres.Migrate(testContext, pool, migrations.Files,
		slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(testContext, `
		INSERT INTO resource_types (id, name, site_id) VALUES (1, 'Server', 'lab');
		INSERT INTO resources (id, name, status, type_id, site_id) VALUES (1, 'srv-01', 'ACTIVE', 1, 'lab');
		INSERT INTO events (id, deleted, keycloak_id, resource_id) VALUES (1, false, 'someone', 1)`); err != nil {
		t.Fatal(err)
	}

	cancelled := func() bool {
		var deleted bool
		if err := pool.QueryRow(testContext, `SELECT deleted FROM events WHERE id = 1`).Scan(&deleted); err != nil {
			t.Fatal(err)
		}
		return deleted
	}

	contents := identity.NewDatabaseSiteContents(pool)

	refused := errors.New("403 Forbidden")
	if err := contents.RemoveBookingsOf(testContext, "someone", func(context.Context) error {
		return refused
	}); !errors.Is(err, refused) {
		t.Fatalf("got %v, want Keycloak's refusal", err)
	}
	if cancelled() {
		t.Fatal("Keycloak refused to remove the person, and their booking was cancelled anyway")
	}

	if err := contents.RemoveBookingsOf(testContext, "someone", func(context.Context) error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !cancelled() {
		t.Error("the person was removed and their booking was not cancelled")
	}
}
