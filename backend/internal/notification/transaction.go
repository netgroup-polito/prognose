package notification

import (
	"context"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// Repository is everything a notification change reads and writes.
type Repository interface {
	Reader
	FindByIdentifier(queryContext context.Context, identifier int64) (Notification, error)
	MarkRead(writeContext context.Context, identifier int64) error
	MarkAllReadFor(writeContext context.Context, keycloakID string) ([]int64, error)
	Remove(writeContext context.Context, identifier int64) error
	Add(writeContext context.Context, userID string, message string, kind string) (Notification, error)
}

// Recorder writes to the audit log.
type Recorder interface {
	Record(writeContext context.Context, action auditlog.RecordedAction) error
}

// Changing holds the stores that take part in one change, bound to the same transaction.
type Changing struct {
	Notifications Repository
	Audit         Recorder
}

// Transactor runs one change inside a transaction.
type Transactor interface {
	Within(changeContext context.Context, change func(Changing) error) error
}

// DatabaseTransactor runs notification changes against a connection pool.
type DatabaseTransactor struct {
	pool postgres.Pool
}

// NewDatabaseTransactor builds a transactor over a pool.
func NewDatabaseTransactor(pool postgres.Pool) *DatabaseTransactor {
	return &DatabaseTransactor{pool: pool}
}

// Within opens a transaction and hands the change the stores bound to it.
func (transactor *DatabaseTransactor) Within(changeContext context.Context, change func(Changing) error) error {
	return postgres.WithinTransaction(changeContext, transactor.pool, func(querier postgres.Querier) error {
		return change(Changing{
			Notifications: NewStore(querier),
			Audit:         auditlog.NewStore(querier),
		})
	})
}
