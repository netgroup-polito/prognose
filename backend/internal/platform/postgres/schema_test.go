package postgres_test

import (
	"testing"

	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

func TestTheRecordedSchemaCoversEveryTableTheServiceUses(t *testing.T) {
	columnsByTable := map[string]int{}
	for _, column := range postgres.ExpectedSchema() {
		columnsByTable[column.Table]++
	}

	expectedTables := []string{
		"audit_logs", "events", "iso_images", "notifications", "resource_types",
		"resources", "ssh_keys", "user_iso_favorites", "webhook_configs", "webhook_logs",
	}

	for _, table := range expectedTables {
		if columnsByTable[table] == 0 {
			t.Fatalf("the recorded schema has no columns for %s", table)
		}
	}

	if len(columnsByTable) != len(expectedTables) {
		t.Fatalf("got %d tables, want %d", len(columnsByTable), len(expectedTables))
	}
}

func TestTheRecordedSchemaKeepsTheTimestampTypesApart(t *testing.T) {
	typeOf := map[string]string{}
	for _, column := range postgres.ExpectedSchema() {
		typeOf[column.Table+"."+column.Name] = column.DataType
	}

	withTimeZone := []string{"events.start_time", "events.end_time", "events.created_at", "resources.created_at"}
	withoutTimeZone := []string{"audit_logs.timestamp", "notifications.created_at", "ssh_keys.created_at"}

	for _, column := range withTimeZone {
		if typeOf[column] != "timestamp with time zone" {
			t.Fatalf("%s is %q, want a zoned timestamp", column, typeOf[column])
		}
	}
	for _, column := range withoutTimeZone {
		if typeOf[column] != "timestamp without time zone" {
			t.Fatalf("%s is %q, want an unzoned timestamp", column, typeOf[column])
		}
	}
}

func TestAMissingColumnIsReportedAndAnExtraOneIsNot(t *testing.T) {
	expected := []postgres.Column{
		{Table: "events", Name: "id", DataType: "bigint"},
		{Table: "events", Name: "title", DataType: "character varying", Nullable: true, MaximumLength: "255"},
	}
	actual := []postgres.Column{
		{Table: "events", Name: "id", DataType: "bigint"},
		{Table: "events", Name: "added_by_the_event_processor", DataType: "text", Nullable: true},
	}

	differences := postgres.CompareSchema(expected, actual)

	if len(differences) != 1 {
		t.Fatalf("got %d differences, want 1: %+v", len(differences), differences)
	}
	if differences[0].Column != "events.title" || differences[0].Reality != "missing" {
		t.Fatalf("got %+v", differences[0])
	}
}

func TestAChangedColumnTypeIsReported(t *testing.T) {
	expected := []postgres.Column{{Table: "events", Name: "start_time", DataType: "timestamp with time zone", Nullable: true}}
	actual := []postgres.Column{{Table: "events", Name: "start_time", DataType: "timestamp without time zone", Nullable: true}}

	differences := postgres.CompareSchema(expected, actual)

	if len(differences) != 1 {
		t.Fatalf("got %d differences, want 1", len(differences))
	}
	if differences[0].Reality != "events.start_time timestamp without time zone nullable" {
		t.Fatalf("got %q", differences[0].Reality)
	}
}
