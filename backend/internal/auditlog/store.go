package auditlog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// ErrNotFound reports that no audit log entry has the requested identifier.
var ErrNotFound = errors.New("Log not found")

// Entry is one recorded action.
type Entry struct {
	Identifier int64
	Timestamp  *time.Time
	Username   *string
	SiteName   *string
	LogType    *string
	EntityType *string
	Action     *string
	EntityID   *string
	Details    *string
	Severity   *string
}

// Statistics are the counts the listing endpoint reports next to the page. They cover the
// whole table rather than the page, as the Java service counts them.
type Statistics struct {
	TotalEntries         int64
	AdministratorEntries int64
	UserEntries          int64
	ErrorEntries         int64
}

// Store reads audit logs from the database.
type Store struct {
	querier postgres.Querier
}

// NewStore builds a store over a connection pool or a transaction.
func NewStore(querier postgres.Querier) *Store {
	return &Store{querier: querier}
}

const selectEntries = `
	SELECT id, timestamp, username, site_name, log_type, entity_type, action, entity_id, details, severity
	FROM audit_logs`

// ListNewestFirst returns one page of entries, newest first, as the Java page request asks.
func (store *Store) ListNewestFirst(queryContext context.Context, page int, size int) ([]Entry, error) {
	return store.list(queryContext, selectEntries+` ORDER BY timestamp DESC LIMIT $1 OFFSET $2`,
		size, page*size)
}

// SearchDetails returns every entry whose details contain the text, ignoring case, newest
// first. The Java search asks for an unbounded page, so it reads them all.
func (store *Store) SearchDetails(queryContext context.Context, searchText string) ([]Entry, error) {
	return store.list(queryContext,
		selectEntries+` WHERE lower(details) LIKE lower($1) ORDER BY timestamp DESC`,
		"%"+searchText+"%")
}

// FindByIdentifier returns one entry, or ErrNotFound.
func (store *Store) FindByIdentifier(queryContext context.Context, identifier int64) (Entry, error) {
	found, err := store.list(queryContext, selectEntries+` WHERE id = $1`, identifier)
	if err != nil {
		return Entry{}, err
	}
	if len(found) == 0 {
		return Entry{}, fmt.Errorf("%w with ID: %d", ErrNotFound, identifier)
	}

	return found[0], nil
}

// Statistics counts the entries of the whole table.
func (store *Store) Statistics(queryContext context.Context) (Statistics, error) {
	const query = `
		SELECT count(*),
		       count(*) FILTER (WHERE log_type = $1),
		       count(*) FILTER (WHERE log_type = $2),
		       count(*) FILTER (WHERE severity = $3)
		FROM audit_logs`

	row := store.querier.QueryRow(queryContext, query, administratorLogType, userLogType, errorSeverity)

	var statistics Statistics
	if err := row.Scan(&statistics.TotalEntries, &statistics.AdministratorEntries,
		&statistics.UserEntries, &statistics.ErrorEntries); err != nil {
		return Statistics{}, fmt.Errorf("counting audit logs: %w", err)
	}

	return statistics, nil
}

func (store *Store) list(queryContext context.Context, query string, arguments ...any) ([]Entry, error) {
	rows, err := store.querier.Query(queryContext, query, arguments...)
	if err != nil {
		return nil, fmt.Errorf("listing audit logs: %w", err)
	}
	defer rows.Close()

	entries := make([]Entry, 0)
	for rows.Next() {
		var entry Entry

		if err := rows.Scan(&entry.Identifier, &entry.Timestamp, &entry.Username, &entry.SiteName,
			&entry.LogType, &entry.EntityType, &entry.Action, &entry.EntityID, &entry.Details,
			&entry.Severity); err != nil {
			return nil, fmt.Errorf("reading an audit log row: %w", err)
		}

		entries = append(entries, entry)
	}

	return entries, rows.Err()
}
