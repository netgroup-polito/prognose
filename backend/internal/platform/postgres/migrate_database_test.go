package postgres

import (
	"context"
	"io"
	"log/slog"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// These run against a real Postgres, because the thing worth proving cannot be proved against
// a fake: that pointing this at a database which already holds the schema leaves every table
// and every row exactly where it was.
//
//	docker run --rm -d -p 55432:5432 -e POSTGRES_PASSWORD=test --name migrate-test postgres:15-alpine
//	TEST_DATABASE_URL=postgres://postgres:test@localhost:55432/postgres go test ./internal/platform/postgres/ -run Database
//
// Skipped when TEST_DATABASE_URL is unset, so an ordinary `go test ./...` does not need Docker.

func connectForTest(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()

	address := os.Getenv("TEST_DATABASE_URL")
	if address == "" {
		t.Skip("set TEST_DATABASE_URL to run the migration tests against a real database")
	}

	testContext := context.Background()
	pool, err := Connect(testContext, ownDatabase(t, address, "migrate_test"))
	if err != nil {
		t.Fatalf("could not connect: %v", err)
	}
	t.Cleanup(pool.Close)

	// Each test starts from nothing, in its own schema-shaped world.
	if _, err := pool.Exec(testContext, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatalf("could not reset the test database: %v", err)
	}

	return pool, testContext
}

// ownDatabase returns the address of a database of this package's own on the same server,
// creating it if need be. Each test resets the schema of the database it uses, and go test
// runs packages in parallel, so two packages sharing one would reset each other's.
func ownDatabase(t *testing.T, address string, name string) string {
	t.Helper()

	server, err := Connect(context.Background(), address)
	if err != nil {
		t.Fatalf("could not connect: %v", err)
	}
	defer server.Close()

	var exists bool
	if err := server.QueryRow(context.Background(),
		`SELECT count(*) > 0 FROM pg_database WHERE datname = $1`, name).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if !exists {
		if _, err := server.Exec(context.Background(), `CREATE DATABASE `+name); err != nil {
			t.Fatalf("could not create the database %s: %v", name, err)
		}
	}

	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	parsed.Path = "/" + name
	return parsed.String()
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestDatabaseFreshGetsTheWholeSchema(t *testing.T) {
	pool, testContext := connectForTest(t)

	applied, err := Migrate(testContext, pool, os.DirFS("../../../migrations"), quietLogger())
	if err != nil {
		t.Fatalf("migrating a fresh database failed: %v", err)
	}
	if applied != 1 {
		t.Errorf("applied %d migrations, want 1", applied)
	}

	present, err := tablesPresent(testContext, pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range expectedTableNames() {
		if !present[table] {
			t.Errorf("%q was not created", table)
		}
	}

	// Not "does it start", but "is it the same schema". AssertExpectedSchema only refuses on
	// a missing column; a column of the wrong type or width is a warning it tolerates. So
	// asserting on the error would have let this pass while a fresh deployment quietly got
	// naive timestamps where production has timezone-aware ones, and half-width columns that
	// truncate — which is exactly what the first version of this migration did.
	actual, err := DescribeSchema(testContext, pool)
	if err != nil {
		t.Fatal(err)
	}
	differences := CompareSchema(ExpectedSchema(), actual)
	for _, difference := range differences {
		t.Errorf("a fresh database differs from production at %s: expected %s, got %s",
			difference.Column, difference.Expectation, difference.Reality)
	}
	if len(differences) > 0 {
		t.Fatalf("%d column(s) differ; a new deployment would not match the existing ones",
			len(differences))
	}
}

func TestDatabaseThatPredatesMigrationsIsLeftAlone(t *testing.T) {
	pool, testContext := connectForTest(t)

	// Stand in for a database the Java services built: the schema is there, and nothing has
	// ever been recorded about migrations because nothing was keeping records.
	statements, err := os.ReadFile("../../../migrations/0001_initial.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(testContext, string(statements)); err != nil {
		t.Fatalf("could not set up a pre-existing schema: %v", err)
	}

	// Something irreplaceable in it.
	if _, err := pool.Exec(testContext, `
		INSERT INTO resource_types (id, name, site_id) VALUES (1, 'Server', 'a-site');
		INSERT INTO resources (id, name, status, type_id, site_id)
		VALUES (1, 'srv-gpu-01', 'ACTIVE', 1, 'a-site')`); err != nil {
		t.Fatalf("could not insert the data that must survive: %v", err)
	}

	applied, err := Migrate(testContext, pool, os.DirFS("../../../migrations"), quietLogger())
	if err != nil {
		t.Fatalf("migrating a database that already had the schema failed: %v", err)
	}
	if applied != 0 {
		t.Errorf("applied %d migrations over a live schema, want 0", applied)
	}

	// The row is still there. If the first migration had been run over the top, the CREATE
	// TABLE would have failed; if anything had dropped and recreated, this would be gone.
	var name string
	if err := pool.QueryRow(testContext,
		`SELECT name FROM resources WHERE id = 1`).Scan(&name); err != nil {
		t.Fatalf("the data did not survive: %v", err)
	}
	if name != "srv-gpu-01" {
		t.Errorf("resource 1 is now %q, want srv-gpu-01", name)
	}

	// Recorded as applied, so the next start does not reconsider.
	var recorded int
	if err := pool.QueryRow(testContext,
		`SELECT count(*) FROM schema_migrations WHERE number = 1`).Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	if recorded != 1 {
		t.Errorf("the first migration was not recorded as applied")
	}
}

func TestDatabaseWithSomeTablesIsRefused(t *testing.T) {
	pool, testContext := connectForTest(t)

	// Half a schema. Every rule that guesses what to do here is destructive in some case, so
	// the only safe answer is to stop.
	if _, err := pool.Exec(testContext, `
		CREATE TABLE resources (id bigint PRIMARY KEY);
		CREATE TABLE events (id bigint PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}

	applied, err := Migrate(testContext, pool, os.DirFS("../../../migrations"), quietLogger())
	if err == nil {
		t.Fatal("a half-built database was accepted; want a refusal")
	}
	if applied != 0 {
		t.Errorf("applied %d migrations to a half-built database, want 0", applied)
	}

	// And it really did leave it alone.
	present, err := tablesPresent(testContext, pool)
	if err != nil {
		t.Fatal(err)
	}
	if present["audit_logs"] {
		t.Error("tables were created despite the refusal")
	}
}

func TestDatabaseMigratingTwiceChangesNothingTheSecondTime(t *testing.T) {
	pool, testContext := connectForTest(t)

	if _, err := Migrate(testContext, pool, os.DirFS("../../../migrations"), quietLogger()); err != nil {
		t.Fatal(err)
	}
	applied, err := Migrate(testContext, pool, os.DirFS("../../../migrations"), quietLogger())
	if err != nil {
		t.Fatalf("running migrations a second time failed: %v", err)
	}
	if applied != 0 {
		t.Errorf("applied %d migrations on the second run, want 0", applied)
	}
}

func TestDatabaseTwoMigratorsAtOnceBothFinishAndLeaveNoLock(t *testing.T) {
	first, testContext := connectForTest(t)

	second, err := Connect(testContext, ownDatabase(t, os.Getenv("TEST_DATABASE_URL"), "migrate_test"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(second.Close)

	// Two replicas starting together. Each has its own pool, as two processes would.
	waitContext, stopWaiting := context.WithTimeout(testContext, 30*time.Second)
	defer stopWaiting()

	type outcome struct {
		applied int
		err     error
	}
	outcomes := make(chan outcome, 2)
	for _, pool := range []*pgxpool.Pool{first, second} {
		go func() {
			applied, err := Migrate(waitContext, pool, os.DirFS("../../../migrations"), quietLogger())
			outcomes <- outcome{applied, err}
		}()
	}

	total := 0
	for range 2 {
		finished := <-outcomes
		if finished.err != nil {
			t.Fatalf("a migrator failed: %v", finished.err)
		}
		total += finished.applied
	}
	if total != 1 {
		t.Errorf("the two migrators applied %d migrations between them, want 1", total)
	}

	// An advisory lock belongs to the connection that took it. Taken and released through a
	// pool, the unlock can land on another connection and do nothing, leaving the lock with an
	// idle connection and a third replica waiting at startup until the first process exits.
	// pgxpool usually hands back the connection it was just given, so the old code rarely did
	// this; the check is here so that nothing reintroduces it.
	var held int
	if err := first.QueryRow(testContext,
		`SELECT count(*) FROM pg_locks
		  WHERE locktype = 'advisory' AND objid = $1
		    AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`,
		migrationLockKey).Scan(&held); err != nil {
		t.Fatal(err)
	}
	if held != 0 {
		t.Errorf("the migration lock is still held by %d connection(s) after both finished", held)
	}

	third, err := Connect(testContext, ownDatabase(t, os.Getenv("TEST_DATABASE_URL"), "migrate_test"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(third.Close)

	thirdContext, stopThird := context.WithTimeout(testContext, 5*time.Second)
	defer stopThird()
	if _, err := Migrate(thirdContext, third, os.DirFS("../../../migrations"), quietLogger()); err != nil {
		t.Fatalf("a third migrator could not run after the first two: %v", err)
	}
}
