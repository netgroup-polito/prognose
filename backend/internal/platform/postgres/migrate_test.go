package postgres

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// The reading and ordering of migration files is worth pinning on its own, because getting it
// wrong means applying schema changes out of order, which is the kind of mistake that is only
// visible once it has already happened somewhere.

func TestMigrationsAreOrderedByNumberNotByName(t *testing.T) {
	// Sorted as text, "10_" comes before "9_". Sorted as numbers it does not, and the number
	// is what decides the order things ran in everywhere else.
	files := fstest.MapFS{
		"0009_ninth.sql": {Data: []byte("SELECT 9")},
		"0010_tenth.sql": {Data: []byte("SELECT 10")},
		"0001_first.sql": {Data: []byte("SELECT 1")},
	}

	loaded, err := readMigrations(files)
	if err != nil {
		t.Fatalf("could not read the migrations: %v", err)
	}

	wanted := []int{1, 9, 10}
	if len(loaded) != len(wanted) {
		t.Fatalf("read %d migrations, want %d", len(loaded), len(wanted))
	}
	for index, number := range wanted {
		if loaded[index].Number != number {
			t.Errorf("position %d is migration %d, want %d", index, loaded[index].Number, number)
		}
	}
}

func TestTwoMigrationsCannotShareANumber(t *testing.T) {
	// Two branches each adding "0002_" is the ordinary way this happens, and it has to be a
	// loud failure: whichever ran first would silently mark the other as applied.
	files := fstest.MapFS{
		"0002_adds_a_column.sql": {Data: []byte("SELECT 1")},
		"0002_adds_a_table.sql":  {Data: []byte("SELECT 2")},
	}

	if _, err := readMigrations(files); err == nil {
		t.Fatal("two migrations numbered 0002 were accepted; want an error")
	}
}

func TestAMigrationMustBeNamedWithALeadingNumber(t *testing.T) {
	for name, files := range map[string]fstest.MapFS{
		"no number":     {"initial.sql": {Data: []byte("SELECT 1")}},
		"not a number":  {"first_thing.sql": {Data: []byte("SELECT 1")}},
		"nothing after": {"0001.sql": {Data: []byte("SELECT 1")}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := readMigrations(files); err == nil {
				t.Error("accepted a badly named migration; want an error")
			}
		})
	}
}

func TestTheFirstMigrationCoversEveryTableTheServiceReads(t *testing.T) {
	// The baseline rule decides what to do by comparing the tables present against the ones
	// the service expects. If the first migration did not create all of them, a fresh database
	// would be left in the state this refuses to touch.
	expected := expectedTableNames()
	if len(expected) != 10 {
		t.Fatalf("the service expects %d tables, want 10", len(expected))
	}

	first, err := readMigrations(embeddedForTest(t))
	if err != nil {
		t.Fatalf("could not read the shipped migrations: %v", err)
	}

	statements := first[0].Statements
	for _, table := range expected {
		if !containsCreateTable(statements, table) {
			t.Errorf("migration %s does not create %q, which the service reads", first[0].Name, table)
		}
	}
}

func TestTheFirstMigrationDoesNotDestroyAnything(t *testing.T) {
	// It runs against databases that may be a mistake away from being live ones.
	first, err := readMigrations(embeddedForTest(t))
	if err != nil {
		t.Fatal(err)
	}

	for _, forbidden := range []string{"DROP TABLE", "DROP COLUMN", "TRUNCATE", "DELETE FROM"} {
		if containsStatement(first[0].Statements, forbidden) {
			t.Errorf("migration %s contains %q", first[0].Name, forbidden)
		}
	}
}

// The shipped migrations live in a sibling package, which this package cannot import without
// a cycle, so the tests read them from disk instead.
func embeddedForTest(t *testing.T) fs.FS {
	t.Helper()
	return os.DirFS("../../../migrations")
}

func containsCreateTable(statements string, table string) bool {
	return strings.Contains(statements, "CREATE TABLE public."+table+" ") ||
		strings.Contains(statements, "CREATE TABLE "+table+" ")
}

// containsStatement looks for a destructive keyword in the SQL only. Comments are stripped
// first: a migration explaining that a column would otherwise truncate is not a TRUNCATE.
func containsStatement(statements string, wanted string) bool {
	var sql strings.Builder
	for _, line := range strings.Split(statements, "\n") {
		if code, _, found := strings.Cut(line, "--"); found {
			sql.WriteString(code)
		} else {
			sql.WriteString(line)
		}
		sql.WriteString("\n")
	}
	return strings.Contains(strings.ToUpper(sql.String()), wanted)
}
