// Package migrations holds the SQL that creates and changes this service's schema.
//
// Files are named <number>_<what it does>.sql and applied in order of that number. A file
// that has been applied anywhere is never edited again: change the schema by adding the next
// one, because an edit to an applied file is a change that already-running databases will
// never see.
//
// Nothing here may drop a table or a column, or rewrite data, without that being the explicit
// and reviewed point of the migration. The runner does not stop you; review does.
package migrations

import "embed"

// Files are the migrations, compiled into the binary so that a deployment carries its own
// schema and there is no separate artefact to keep in step with the image.
//
//go:embed *.sql
var Files embed.FS
