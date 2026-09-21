package resourcetype

import (
	"context"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// Repository is everything a resource type change reads and writes.
type Repository interface {
	Reader
	Add(writeContext context.Context, wanted ResourceType) (ResourceType, error)
	Replace(writeContext context.Context, changed ResourceType) error
	Remove(writeContext context.Context, identifier int64) error
	IsInUse(queryContext context.Context, identifier int64) (bool, error)
}

// Recorder writes to the audit log.
type Recorder interface {
	Record(writeContext context.Context, action auditlog.RecordedAction) error
}

// Changing holds the stores that take part in one change, bound to the same transaction.
type Changing struct {
	ResourceTypes Repository
	Audit         Recorder
}

// Transactor runs one change inside a transaction.
type Transactor interface {
	Within(changeContext context.Context, change func(Changing) error) error
}

// DatabaseTransactor runs changes against a connection pool.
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
			ResourceTypes: NewStore(querier),
			Audit:         auditlog.NewStore(querier),
		})
	})
}
