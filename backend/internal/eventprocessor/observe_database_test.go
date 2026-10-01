package eventprocessor

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
	"github.com/netgroup-polito/prognose/backend/internal/webhook"
	"github.com/netgroup-polito/prognose/backend/migrations"
)

// These run against a real Postgres, as a role holding the grants a deployment in observe mode
// is given on a database it shares, from deploy/observe-mode-role.sql: no UPDATE of the two
// announced flags on events, and no DELETE from events. Any write observe mode tried would then be refused by the database and
// logged as an error, which is what the tests look for.
//
//	docker run --rm -d -p 55432:5432 -e POSTGRES_PASSWORD=test --name migrate-test postgres:15-alpine
//	TEST_DATABASE_URL=postgres://postgres:test@localhost:55432/postgres go test ./internal/eventprocessor/ -run Database
//
// Skipped when TEST_DATABASE_URL is unset.

const observerRole = "announcer_observer_test"

// observerGrants reads deploy/observe-mode-role.sql, the script a deployment in observe mode
// is given its database role with, and turns its psql variables into plain SQL, so the test
// exercises the grants a real deployment gets rather than a copy of them.
func observerGrants(t *testing.T, database string) string {
	t.Helper()
	script, err := os.ReadFile("../../../deploy/observe-mode-role.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(script)
	sql = strings.ReplaceAll(sql, `:"role"`, `"`+observerRole+`"`)
	sql = strings.ReplaceAll(sql, `:'role'`, `'`+observerRole+`'`)
	sql = strings.ReplaceAll(sql, `:'password'`, `'observer'`)
	sql = strings.ReplaceAll(sql,
		`SELECT format('GRANT CONNECT ON DATABASE %I TO %I', current_database(), '`+observerRole+`') \gexec`,
		`GRANT CONNECT ON DATABASE "`+database+`" TO "`+observerRole+`";`)
	if strings.Contains(sql, `:"`) || strings.Contains(sql, `:'`) || strings.Contains(sql, `\gexec`) {
		t.Fatal("deploy/observe-mode-role.sql uses a psql form this test does not translate")
	}
	return sql
}

type bookingsForTest struct {
	starting, ended, cancelled int64
}

func prepareDatabase(t *testing.T) (*pgxpool.Pool, *pgxpool.Pool, bookingsForTest) {
	t.Helper()

	address := os.Getenv("TEST_DATABASE_URL")
	if address == "" {
		t.Skip("set TEST_DATABASE_URL to run the announcer against a real database")
	}
	testContext := context.Background()

	address = ownDatabase(t, address, "announcer_test")
	owner, err := postgres.Connect(testContext, address)
	if err != nil {
		t.Fatalf("could not connect: %v", err)
	}
	t.Cleanup(owner.Close)

	// The role's privileges are all in this database, so dropping what it owns here is
	// enough for the role itself to be dropped.
	if _, err := owner.Exec(testContext, `
		DO $$ BEGIN
			IF EXISTS (SELECT FROM pg_roles WHERE rolname = '`+observerRole+`') THEN
				DROP OWNED BY `+observerRole+`;
			END IF;
		END $$;
		DROP SCHEMA public CASCADE; CREATE SCHEMA public;
		DROP ROLE IF EXISTS `+observerRole); err != nil {
		t.Fatalf("could not reset the test database: %v", err)
	}
	if _, err := postgres.Migrate(testContext, owner, migrations.Files, quiet()); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(testContext, observerGrants(t, "announcer_test")); err != nil {
		t.Fatalf("could not create the observer role: %v", err)
	}

	now := time.Now().UTC()
	if _, err := owner.Exec(testContext, `
		INSERT INTO resource_types (id, name, site_id) VALUES (1, 'Server', 'lab');
		INSERT INTO resources (id, name, status, type_id, site_id) VALUES (1, 'srv-01', 'ACTIVE', 1, 'lab')`); err != nil {
		t.Fatalf("could not add the resource: %v", err)
	}
	if _, err := owner.Exec(testContext, `
		INSERT INTO events (id, title, deleted, start_time, end_time, resource_id) VALUES
			(1, 'starting soon', false, $1, $1::timestamptz + interval '1 hour', 1),
			(2, 'just ended',    false, $2::timestamptz - interval '1 hour', $2, 1),
			(3, 'cancelled',     true,  $1::timestamptz + interval '1 day', $1::timestamptz + interval '2 days', 1)`,
		now.Add(2*time.Minute), now.Add(-20*time.Second)); err != nil {
		t.Fatalf("could not add the bookings: %v", err)
	}

	observerAddress, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	observerAddress.User = url.UserPassword(observerRole, "observer")
	observer, err := postgres.Connect(testContext, observerAddress.String())
	if err != nil {
		t.Fatalf("could not connect as the observer: %v", err)
	}
	t.Cleanup(observer.Close)

	return owner, observer, bookingsForTest{starting: 1, ended: 2, cancelled: 3}
}

// ownDatabase returns the address of a database of this package's own on the same server,
// creating it if need be, so that go test running packages in parallel does not have two of
// them resetting the same schema.
func ownDatabase(t *testing.T, address string, name string) string {
	t.Helper()

	server, err := postgres.Connect(context.Background(), address)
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

// provisionerForTest records every delivery it is sent.
type provisionerForTest struct {
	mutex    sync.Mutex
	received []payload
}

func (provisioner *provisionerForTest) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	body, _ := io.ReadAll(request.Body)
	var delivered payload
	_ = json.Unmarshal(body, &delivered)

	provisioner.mutex.Lock()
	provisioner.received = append(provisioner.received, delivered)
	provisioner.mutex.Unlock()
	writer.WriteHeader(http.StatusOK)
}

func (provisioner *provisionerForTest) announcements() []string {
	provisioner.mutex.Lock()
	defer provisioner.mutex.Unlock()
	var seen []string
	for _, delivered := range provisioner.received {
		seen = append(seen, delivered.EventType+" "+delivered.EventID)
	}
	slices.Sort(seen)
	return seen
}

func staticProvisionerAt(t *testing.T, address string) *webhook.StaticProvisioners {
	t.Helper()
	path := filepath.Join(t.TempDir(), "provisioners.yaml")
	contents := "provisioners:\n  - {id: 1, name: test, url: \"" + address + "\", secretVariable: TEST_SECRET}\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	static, err := webhook.LoadStaticProvisioners(path, func(string) string { return "key" })
	if err != nil {
		t.Fatal(err)
	}
	return static
}

// errorsLogged records every error a processor logs.
type errorsLogged struct {
	mutex    sync.Mutex
	messages []string
}

func (logged *errorsLogged) Enabled(context.Context, slog.Level) bool { return true }
func (logged *errorsLogged) WithAttrs([]slog.Attr) slog.Handler       { return logged }
func (logged *errorsLogged) WithGroup(string) slog.Handler            { return logged }
func (logged *errorsLogged) Handle(_ context.Context, record slog.Record) error {
	if record.Level >= slog.LevelError {
		logged.mutex.Lock()
		logged.messages = append(logged.messages, record.Message)
		logged.mutex.Unlock()
	}
	return nil
}

type bookingState struct {
	exists         bool
	startAnnounced bool
	endAnnounced   bool
}

func stateOf(t *testing.T, pool *pgxpool.Pool, identifier int64) bookingState {
	t.Helper()
	var state bookingState
	err := pool.QueryRow(context.Background(), `
		SELECT count(*) > 0, coalesce(bool_or(start_notified_at IS NOT NULL), false),
		       coalesce(bool_or(end_notified_at IS NOT NULL), false)
		FROM events WHERE id = $1`, identifier).Scan(&state.exists, &state.startAnnounced, &state.endAnnounced)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func TestDatabaseObserveModeAnnouncesOnceAndWritesNothing(t *testing.T) {
	owner, observer, bookings := prepareDatabase(t)

	provisioner := &provisionerForTest{}
	server := httptest.NewServer(provisioner)
	defer server.Close()

	logged := &errorsLogged{}
	processor := NewProcessor(observer, emptyDirectory{}, slog.New(logged), time.Minute,
		Options{Observe: true, Static: staticProvisionerAt(t, server.URL)})

	// Twice, as two consecutive sweeps would: the bookings are still in their windows, and
	// nothing was marked, so only the memory of what was sent keeps them from going out again.
	processor.sweep(context.Background())
	processor.sweep(context.Background())

	want := []string{"EVENT_DELETED 3", "EVENT_END 2", "EVENT_START 1"}
	if got := provisioner.announcements(); !slices.Equal(got, want) {
		t.Errorf("the provisioner was told %v, want %v", got, want)
	}
	if len(logged.messages) > 0 {
		t.Errorf("observe mode tried something the database refused: %v", logged.messages)
	}

	if state := stateOf(t, owner, bookings.starting); state.startAnnounced {
		t.Error("observe mode marked a start as announced")
	}
	if state := stateOf(t, owner, bookings.ended); state.endAnnounced {
		t.Error("observe mode marked an end as announced")
	}
	if state := stateOf(t, owner, bookings.cancelled); !state.exists {
		t.Error("observe mode removed a cancelled booking")
	}
}

func TestDatabaseObserveModeSeesBookingsAnotherAnnouncerHasMarked(t *testing.T) {
	owner, observer, _ := prepareDatabase(t)

	// What production's announcer will have done within a minute of each booking entering
	// its window.
	if _, err := owner.Exec(context.Background(),
		`UPDATE events SET start_notified_at = now(), end_notified_at = now()`); err != nil {
		t.Fatal(err)
	}

	provisioner := &provisionerForTest{}
	server := httptest.NewServer(provisioner)
	defer server.Close()

	processor := NewProcessor(observer, emptyDirectory{}, quiet(), time.Minute,
		Options{Observe: true, Static: staticProvisionerAt(t, server.URL)})
	processor.sweep(context.Background())

	want := []string{"EVENT_DELETED 3", "EVENT_END 2", "EVENT_START 1"}
	if got := provisioner.announcements(); !slices.Equal(got, want) {
		t.Errorf("the provisioner was told %v, want %v", got, want)
	}
}

func TestDatabaseTheObserverGrantsRefuseNormalMode(t *testing.T) {
	// The other half of the safeguard: were observe mode ever to write, the role would stop
	// it. Normal mode stands in for that mistake.
	owner, observer, bookings := prepareDatabase(t)

	server := httptest.NewServer(&provisionerForTest{})
	defer server.Close()

	logged := &errorsLogged{}
	processor := NewProcessor(observer, emptyDirectory{}, slog.New(logged), time.Minute,
		Options{Static: staticProvisionerAt(t, server.URL)})
	processor.sweep(context.Background())

	if len(logged.messages) != 3 {
		t.Errorf("the role refused %d writes, want 3 (two marks and a purge): %v",
			len(logged.messages), logged.messages)
	}
	if stateOf(t, owner, bookings.starting).startAnnounced || stateOf(t, owner, bookings.ended).endAnnounced ||
		!stateOf(t, owner, bookings.cancelled).exists {
		t.Error("a write the role should refuse went through")
	}
}

func TestDatabaseNormalModeMarksAndPurges(t *testing.T) {
	owner, _, bookings := prepareDatabase(t)

	server := httptest.NewServer(&provisionerForTest{})
	defer server.Close()

	processor := NewProcessor(owner, emptyDirectory{}, quiet(), time.Minute,
		Options{Static: staticProvisionerAt(t, server.URL)})
	processor.sweep(context.Background())

	if !stateOf(t, owner, bookings.starting).startAnnounced {
		t.Error("the start was not marked")
	}
	if !stateOf(t, owner, bookings.ended).endAnnounced {
		t.Error("the end was not marked")
	}
	if stateOf(t, owner, bookings.cancelled).exists {
		t.Error("the cancelled booking was not removed")
	}
}
