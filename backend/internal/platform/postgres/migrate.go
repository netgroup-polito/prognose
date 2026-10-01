package postgres

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The number a lock is taken under. Any constant would do; it only has to be the same in
// every process, so that two replicas starting at once cannot both migrate.
const migrationLockKey = 8_246_113

// appliedMigration is one row of the record this keeps of its own work.
type appliedMigration struct {
	Number int
	Name   string
}

// Migrate brings the database up to date with the migrations given, and returns the number it
// applied.
//
// It is built around one rule: **it must be safe to run against a database that already has
// this schema**, because most of them do. Every deployment of this system predates the
// existence of migrations — the two Java services created the tables with Hibernate, and the
// schema was a by-product of their entity classes. Running the first migration against one of
// those would fail on the first CREATE TABLE, and a runner that tried to "fix" that by
// dropping anything would destroy a live database.
//
// So before it applies anything it works out which of three states it is in:
//
//   - **A fresh database.** None of the expected tables exist and nothing has been recorded.
//     Everything is applied.
//   - **A database that predates migrations.** The tables are all there but nothing has been
//     recorded, because nothing was keeping records. The first migration is marked as applied
//     *without being run*, which is the step usually called baselining, and anything after it
//     is applied normally.
//   - **A database that is partly there.** Some expected tables exist and some do not. Nothing
//     is applied and the caller is told, because no rule that guesses here is safe.
//
// Migrations run one transaction each, so a failure leaves the ones before it applied and the
// one that failed not applied at all.
func Migrate(startupContext context.Context, pool *pgxpool.Pool, files fs.FS, logger *slog.Logger) (int, error) {
	planned, err := readMigrations(files)
	if err != nil {
		return 0, err
	}
	if len(planned) == 0 {
		return 0, fmt.Errorf("no migrations were found to apply")
	}

	// An advisory lock belongs to the connection that took it. Taken through the pool, the
	// lock and the unlock can land on different connections: the unlock then does nothing, and
	// the lock stays held by an idle pooled connection until the process exits, so a second
	// replica waits at startup for as long as the first one runs. Everything below therefore
	// runs on this one connection.
	connection, err := pool.Acquire(startupContext)
	if err != nil {
		return 0, fmt.Errorf("could not reserve a connection for migrating: %w", err)
	}
	defer connection.Release()

	return migrateOn(startupContext, connection, planned, logger)
}

// migrateOn does the work of Migrate on the one connection it was given, which is what pool
// is in here: every statement, the lock included, goes over it.
func migrateOn(startupContext context.Context, pool Pool, planned []migrationFile,
	logger *slog.Logger) (int, error) {

	// Held for the whole run, so a second replica starting at the same moment waits rather
	// than applying the same file twice.
	if _, err := pool.Exec(startupContext, `SELECT pg_advisory_lock($1)`, migrationLockKey); err != nil {
		return 0, fmt.Errorf("could not take the migration lock: %w", err)
	}
	defer func() {
		_, _ = pool.Exec(context.WithoutCancel(startupContext),
			`SELECT pg_advisory_unlock($1)`, migrationLockKey)
	}()

	if err := createMigrationRecord(startupContext, pool); err != nil {
		return 0, err
	}

	applied, err := readApplied(startupContext, pool)
	if err != nil {
		return 0, err
	}

	if len(applied) == 0 {
		baselined, err := baselineIfSchemaAlreadyExists(startupContext, pool, planned[0], logger)
		if err != nil {
			return 0, err
		}
		if baselined {
			applied[planned[0].Number] = true
		}
	}

	count := 0
	for _, migration := range planned {
		if applied[migration.Number] {
			continue
		}
		if err := applyOne(startupContext, pool, migration, logger); err != nil {
			return count, err
		}
		count++
	}

	if count == 0 {
		logger.Info("the database schema is already up to date",
			slog.Int("db.migration.applied", len(applied)))
	}
	return count, nil
}

// baselineIfSchemaAlreadyExists reports whether the first migration was recorded as applied
// without being run, because the tables it creates are already present.
func baselineIfSchemaAlreadyExists(startupContext context.Context, pool Pool,
	first migrationFile, logger *slog.Logger) (bool, error) {

	present, err := tablesPresent(startupContext, pool)
	if err != nil {
		return false, err
	}

	wanted := expectedTableNames()
	found := make([]string, 0, len(wanted))
	absent := make([]string, 0, len(wanted))
	for _, table := range wanted {
		if present[table] {
			found = append(found, table)
		} else {
			absent = append(absent, table)
		}
	}

	switch {
	case len(found) == 0:
		// Nothing of ours is here. A genuinely fresh database.
		return false, nil

	case len(absent) == 0:
		// Everything is here and nothing was recorded, so this database was built by the Java
		// services before migrations existed. Record the first migration as done rather than
		// running it over the top of live tables.
		if err := recordApplied(startupContext, pool, first); err != nil {
			return false, err
		}
		logger.Warn("this database already had the schema, so the first migration was recorded as applied without being run",
			slog.String("db.migration", first.Name),
			slog.Int("db.table.count", len(found)))
		return true, nil

	default:
		// Ambiguous, and every way of guessing is destructive in some circumstance.
		return false, fmt.Errorf(
			"this database has %d of the %d expected tables (missing: %s) and no migration record, "+
				"so it is neither empty nor a database this service can recognise; "+
				"nothing was applied",
			len(found), len(wanted), strings.Join(absent, ", "))
	}
}

func applyOne(startupContext context.Context, pool Pool, migration migrationFile,
	logger *slog.Logger) error {

	logger.Info("applying a migration", slog.String("db.migration", migration.Name))

	err := WithinTransaction(startupContext, pool, func(transaction Querier) error {
		if _, err := transaction.Exec(startupContext, migration.Statements); err != nil {
			return err
		}
		_, err := transaction.Exec(startupContext,
			`INSERT INTO schema_migrations (number, name) VALUES ($1, $2)`,
			migration.Number, migration.Name)
		return err
	})
	if err != nil {
		return fmt.Errorf("migration %s failed and was rolled back: %w", migration.Name, err)
	}
	return nil
}

func createMigrationRecord(startupContext context.Context, pool Pool) error {
	_, err := pool.Exec(startupContext, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			number     integer PRIMARY KEY,
			name       text        NOT NULL,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`)
	if err != nil {
		return fmt.Errorf("could not create the migration record: %w", err)
	}
	return nil
}

func readApplied(startupContext context.Context, pool Pool) (map[int]bool, error) {
	rows, err := pool.Query(startupContext, `SELECT number FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	applied := map[int]bool{}
	for rows.Next() {
		var number int
		if err := rows.Scan(&number); err != nil {
			return nil, err
		}
		applied[number] = true
	}
	return applied, rows.Err()
}

func recordApplied(startupContext context.Context, pool Pool, migration migrationFile) error {
	_, err := pool.Exec(startupContext,
		`INSERT INTO schema_migrations (number, name) VALUES ($1, $2)`,
		migration.Number, migration.Name)
	return err
}

// tablesPresent reports which tables the public schema currently holds.
func tablesPresent(startupContext context.Context, pool Pool) (map[string]bool, error) {
	rows, err := pool.Query(startupContext,
		`SELECT table_name FROM information_schema.tables
		  WHERE table_schema = 'public' AND table_type = 'BASE TABLE'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	present := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		present[name] = true
	}
	return present, rows.Err()
}

// expectedTableNames are the tables this service reads, taken from the recorded schema so the
// two cannot drift apart.
func expectedTableNames() []string {
	seen := map[string]bool{}
	var names []string
	for _, column := range ExpectedSchema() {
		if !seen[column.Table] {
			seen[column.Table] = true
			names = append(names, column.Table)
		}
	}
	sort.Strings(names)
	return names
}

// migrationFile is one file to apply.
type migrationFile struct {
	Number     int
	Name       string
	Statements string
}

// readMigrations loads the files and puts them in the order their numbers give.
func readMigrations(files fs.FS) ([]migrationFile, error) {
	entries, err := fs.Glob(files, "*.sql")
	if err != nil {
		return nil, err
	}

	var loaded []migrationFile
	numbers := map[int]string{}

	for _, entry := range entries {
		name := path.Base(entry)
		digits, _, found := strings.Cut(name, "_")
		if !found {
			return nil, fmt.Errorf("migration %q is not named <number>_<what it does>.sql", name)
		}
		number, err := strconv.Atoi(digits)
		if err != nil {
			return nil, fmt.Errorf("migration %q does not start with a number", name)
		}
		if previous, clash := numbers[number]; clash {
			return nil, fmt.Errorf("migrations %q and %q share the number %d", previous, name, number)
		}
		numbers[number] = name

		statements, err := fs.ReadFile(files, entry)
		if err != nil {
			return nil, err
		}
		loaded = append(loaded, migrationFile{Number: number, Name: name, Statements: string(statements)})
	}

	sort.Slice(loaded, func(first, second int) bool {
		return loaded[first].Number < loaded[second].Number
	})
	return loaded, nil
}
