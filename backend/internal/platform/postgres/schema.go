package postgres

import (
	"context"
	_ "embed"
	"fmt"
	"sort"
	"strings"
)

//go:embed expected-schema.txt
var expectedSchemaFixture string

// Column is one column as the database reports it in information_schema.
type Column struct {
	Table         string
	Name          string
	DataType      string
	Nullable      bool
	MaximumLength string
}

func (column Column) String() string {
	length := ""
	if column.MaximumLength != "" {
		length = "(" + column.MaximumLength + ")"
	}

	nullability := "not null"
	if column.Nullable {
		nullability = "nullable"
	}

	return fmt.Sprintf("%s.%s %s%s %s", column.Table, column.Name, column.DataType, length, nullability)
}

// SchemaDifference is one way the live database departs from what the service expects.
type SchemaDifference struct {
	Column      string
	Expectation string
	Reality     string

	// Missing says whether the column is absent altogether, which is the only difference
	// the service refuses to start on.
	Missing bool
}

// ExpectedSchema returns the schema recorded from a production database the Java services
// built, which the Go service is written against. backend/migrations creates the same
// schema on a fresh database, and the service checks at startup that it is what it finds.
func ExpectedSchema() []Column {
	return parseSchemaFixture(expectedSchemaFixture)
}

// DescribeSchema reads the columns of the public schema from the database.
func DescribeSchema(queryContext context.Context, querier Querier) ([]Column, error) {
	const query = `
		SELECT table_name, column_name, data_type, is_nullable,
		       coalesce(character_maximum_length::text, '')
		FROM information_schema.columns
		WHERE table_schema = 'public'
		ORDER BY table_name, ordinal_position`

	rows, err := querier.Query(queryContext, query)
	if err != nil {
		return nil, fmt.Errorf("reading the database schema: %w", err)
	}
	defer rows.Close()

	var columns []Column
	for rows.Next() {
		var column Column
		var nullable string

		if err := rows.Scan(&column.Table, &column.Name, &column.DataType, &nullable, &column.MaximumLength); err != nil {
			return nil, fmt.Errorf("reading a schema row: %w", err)
		}

		column.Nullable = nullable == "YES"
		columns = append(columns, column)
	}

	return columns, rows.Err()
}

// CompareSchema reports the columns the service needs that the database does not provide,
// or provides differently. Columns the database has and the service does not know about
// are not differences: a database the Java services built may still be shared with them, and
// Hibernate may add columns of its own.
//
// A difference is fatal only when a column is missing, because a query naming it cannot
// work. A column that exists with another type or length is reported but tolerated: the
// production schema grew through Hibernate's update mode and no longer matches what a
// fresh install creates, so a database built today has shorter text columns and unzoned
// timestamps. Refusing to start on those would make the service unusable everywhere except
// production.
func CompareSchema(expected []Column, actual []Column) []SchemaDifference {
	actualByName := map[string]Column{}
	for _, column := range actual {
		actualByName[column.Table+"."+column.Name] = column
	}

	var differences []SchemaDifference
	for _, expectedColumn := range expected {
		name := expectedColumn.Table + "." + expectedColumn.Name

		actualColumn, present := actualByName[name]
		if !present {
			differences = append(differences, SchemaDifference{
				Column:      name,
				Expectation: expectedColumn.String(),
				Reality:     "missing",
				Missing:     true,
			})
			continue
		}

		if actualColumn != expectedColumn {
			differences = append(differences, SchemaDifference{
				Column:      name,
				Expectation: expectedColumn.String(),
				Reality:     actualColumn.String(),
			})
		}
	}

	sort.Slice(differences, func(first int, second int) bool {
		return differences[first].Column < differences[second].Column
	})
	return differences
}

func parseSchemaFixture(fixture string) []Column {
	var columns []Column

	for _, line := range strings.Split(strings.TrimSpace(fixture), "\n") {
		fields := strings.Split(strings.TrimSpace(line), "|")
		if len(fields) != 5 {
			continue
		}

		columns = append(columns, Column{
			Table:         fields[0],
			Name:          fields[1],
			DataType:      fields[2],
			Nullable:      fields[3] == "YES",
			MaximumLength: fields[4],
		})
	}

	return columns
}
