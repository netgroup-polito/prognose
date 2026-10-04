package booking_test

import (
	"context"
	"io"
	"log/slog"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/booking"
	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
	"github.com/netgroup-polito/prognose/backend/migrations"
)

// Runs against a real Postgres; skipped when TEST_DATABASE_URL is unset. See
// internal/platform/postgres/migrate_database_test.go for how to start one.

func TestDatabaseThePeriodReturnsEveryBookingThatOverlapsIt(t *testing.T) {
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
	_ = server.QueryRow(testContext, `SELECT count(*) > 0 FROM pg_database WHERE datname = 'booking_test'`).Scan(&exists)
	if !exists {
		if _, err := server.Exec(testContext, `CREATE DATABASE booking_test`); err != nil {
			t.Fatal(err)
		}
	}
	server.Close()

	own, _ := url.Parse(address)
	own.Path = "/booking_test"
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
		INSERT INTO resources (id, name, status, type_id, site_id) VALUES (1, 'srv-01', 'ACTIVE', 1, 'lab')`); err != nil {
		t.Fatal(err)
	}

	// The period the calendar asks for, and one booking for each way a booking can sit
	// against it.
	from := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	until := time.Date(2026, 11, 30, 23, 59, 59, 0, time.UTC)
	day := 24 * time.Hour

	bookings := []struct {
		title   string
		start   time.Time
		end     time.Time
		deleted bool
		wanted  bool
	}{
		{"began before, ends inside", from.Add(-60 * day), from.Add(10 * day), false, true},
		{"began before, ends after", from.Add(-60 * day), until.Add(60 * day), false, true},
		{"inside", from.Add(5 * day), from.Add(6 * day), false, true},
		{"begins inside, ends after", until.Add(-day), until.Add(30 * day), false, true},
		{"ends exactly as the period begins", from.Add(-day), from, false, true},
		{"begins exactly as the period ends", until, until.Add(day), false, true},
		{"ended before", from.Add(-30 * day), from.Add(-day), false, false},
		{"begins after", until.Add(day), until.Add(2 * day), false, false},
		{"cancelled, though it overlaps", from.Add(-60 * day), until.Add(60 * day), true, false},
	}
	for _, booked := range bookings {
		if _, err := pool.Exec(testContext,
			`INSERT INTO events (title, deleted, start_time, end_time, resource_id) VALUES ($1, $2, $3, $4, 1)`,
			booked.title, booked.deleted, booked.start, booked.end); err != nil {
			t.Fatal(err)
		}
	}

	found, err := booking.NewStore(pool).ListOverlapping(testContext, from, until)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, returned := range found {
		titles = append(titles, *returned.Title)
	}

	for _, booked := range bookings {
		if slices.Contains(titles, booked.title) != booked.wanted {
			t.Errorf("%q: returned = %v, want %v", booked.title, !booked.wanted, booked.wanted)
		}
	}
}
