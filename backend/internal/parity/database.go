package parity

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ComparedTables are the tables a run compares after replaying the cases. Both databases
// begin as copies of one another, including the sequence values, so the same ordered
// scenario should leave them identical row for row — a difference is a write one service
// made and the other did not.
var ComparedTables = []string{
	"events",
	"audit_logs",
	"notifications",
	"resources",
	"resource_types",
	"iso_images",
	"user_iso_favorites",
	"ssh_keys",
	"webhook_configs",
	"webhook_logs",
}

// volatileColumns hold a clock reading rather than a decision. Two services cannot write
// the same instant, so these are compared for presence only: a row that has one on one
// side must have one on the other.
var volatileColumns = map[string]bool{
	"created_at": true,
	"updated_at": true,
	"timestamp":  true,
	// Written when a booking is announced as starting or ending. Which bookings have been
	// announced is the decision and is compared; when each service's clock said so is not.
	"start_notified_at": true,
	"end_notified_at":   true,
}

// TableDifference is one disagreement between the two databases.
type TableDifference struct {
	Table       string
	Description string
}

// CompareDatabases reads every compared table from both databases and reports how they
// differ.
func CompareDatabases(compareContext context.Context, referenceURL string, candidateURL string,
	referenceName string, candidateName string, paired map[string]string) ([]TableDifference, error) {

	reference, err := pgx.Connect(compareContext, referenceURL)
	if err != nil {
		return nil, fmt.Errorf("reaching the %s database: %w", referenceName, err)
	}
	defer reference.Close(compareContext)

	candidate, err := pgx.Connect(compareContext, candidateURL)
	if err != nil {
		return nil, fmt.Errorf("reaching the %s database: %w", candidateName, err)
	}
	defer candidate.Close(compareContext)

	var differences []TableDifference
	for _, table := range ComparedTables {
		found, err := compareTable(compareContext, reference, candidate, table,
			referenceName, candidateName, paired)
		if err != nil {
			return nil, err
		}
		differences = append(differences, found...)
	}

	return differences, nil
}

func compareTable(compareContext context.Context, reference *pgx.Conn, candidate *pgx.Conn,
	table string, referenceName string, candidateName string,
	paired map[string]string) ([]TableDifference, error) {

	columns, err := columnsOf(compareContext, reference, table)
	if err != nil {
		return nil, err
	}
	if len(columns) == 0 {
		return nil, nil
	}

	referenceRows, err := readTable(compareContext, reference, table, columns)
	if err != nil {
		return nil, fmt.Errorf("reading %s from %s: %w", table, referenceName, err)
	}
	candidateRows, err := readTable(compareContext, candidate, table, columns)
	if err != nil {
		return nil, fmt.Errorf("reading %s from %s: %w", table, candidateName, err)
	}

	if len(referenceRows) != len(candidateRows) {
		return []TableDifference{{
			Table: table,
			Description: fmt.Sprintf("%s holds %d rows and %s holds %d",
				referenceName, len(referenceRows), candidateName, len(candidateRows)),
		}}, nil
	}

	var differences []TableDifference
	for index := range referenceRows {
		for position, column := range columns {
			expected, actual := referenceRows[index][position], candidateRows[index][position]

			if volatileColumns[column] {
				if (expected == nil) != (actual == nil) {
					differences = append(differences, TableDifference{
						Table: table,
						Description: fmt.Sprintf("row %d: %s is %s in %s and %s in %s",
							index+1, column, presenceOf(expected), referenceName,
							presenceOf(actual), candidateName),
					})
				}
				continue
			}

			if !sameValue(expected, readThrough(actual, paired)) {
				differences = append(differences, TableDifference{
					Table: table,
					Description: fmt.Sprintf("row %d: %s is %s in %s and %s in %s",
						index+1, column, describeValue(expected), referenceName,
						describeValue(actual), candidateName),
				})
			}
		}
	}

	return differences, nil
}

// columnsOf lists a table's columns in name order, so that both databases are read the
// same way whatever order they happen to store them in.
func columnsOf(queryContext context.Context, connection *pgx.Conn, table string) ([]string, error) {
	rows, err := connection.Query(queryContext,
		`SELECT column_name FROM information_schema.columns
		 WHERE table_schema = 'public' AND table_name = $1`, table)
	if err != nil {
		return nil, fmt.Errorf("listing the columns of %s: %w", table, err)
	}
	defer rows.Close()

	var columns []string
	for rows.Next() {
		var column string
		if err := rows.Scan(&column); err != nil {
			return nil, err
		}
		columns = append(columns, column)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sort.Strings(columns)
	return columns, nil
}

func readTable(queryContext context.Context, connection *pgx.Conn, table string,
	columns []string) ([][]*string, error) {

	selected := make([]string, 0, len(columns))
	for _, column := range columns {
		selected = append(selected, fmt.Sprintf("%q::text", column))
	}

	query := fmt.Sprintf("SELECT %s FROM %q ORDER BY %s",
		strings.Join(selected, ", "), table, orderingOf(columns))

	rows, err := connection.Query(queryContext, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var collected [][]*string
	for rows.Next() {
		values := make([]*string, len(columns))
		targets := make([]any, len(columns))
		for index := range values {
			targets[index] = &values[index]
		}

		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		collected = append(collected, values)
	}

	return collected, rows.Err()
}

// orderingOf puts the rows in the same sequence on both sides: by identifier where a table
// has one, and by every column otherwise.
func orderingOf(columns []string) string {
	for _, column := range columns {
		if column == "id" {
			return `"id"`
		}
	}

	ordered := make([]string, 0, len(columns))
	for _, column := range columns {
		ordered = append(ordered, fmt.Sprintf("%q", column))
	}

	return strings.Join(ordered, ", ")
}

// readThrough rewrites a value the candidate wrote so that an identifier it was given
// reads as the one the reference was given for the same thing. A row records a site
// inside its details as well as in its own column, so the rewriting is textual.
func readThrough(value *string, paired map[string]string) *string {
	if value == nil || len(paired) == 0 {
		return value
	}

	rewritten := *value
	for candidateValue, referenceValue := range paired {
		rewritten = strings.ReplaceAll(rewritten, candidateValue, referenceValue)
	}

	return &rewritten
}

func sameValue(expected *string, actual *string) bool {
	if expected == nil || actual == nil {
		return expected == actual
	}
	if *expected == *actual {
		return true
	}

	// A column that holds a whole JSON document — a webhook log keeps the body it sent
	// that way — is read as a document, so that an instant inside it is treated like the
	// instants in the columns beside it.
	if sameDocument(*expected, *actual) {
		return true
	}

	return javaObjectAddress.ReplaceAllString(*expected, "@") ==
		javaObjectAddress.ReplaceAllString(*actual, "@")
}

func sameDocument(expected string, actual string) bool {
	expectedCanonical, expectedIsJSON := canonicalJSONWithoutMoments([]byte(expected))
	actualCanonical, actualIsJSON := canonicalJSONWithoutMoments([]byte(actual))

	return expectedIsJSON && actualIsJSON && expectedCanonical == actualCanonical
}

func describeValue(value *string) string {
	if value == nil {
		return "empty"
	}
	return fmt.Sprintf("%q", *value)
}

func presenceOf(value *string) string {
	if value == nil {
		return "empty"
	}
	return "set"
}
