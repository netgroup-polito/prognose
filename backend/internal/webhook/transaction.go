package webhook

import (
	"context"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// Repository is everything a webhook change reads and writes.
type Repository interface {
	Reader
	FindSecret(queryContext context.Context, identifier int64) (string, error)
	ResourceSiteOf(queryContext context.Context, resourceID int64) (string, error)
	ResourceTypeSiteOf(queryContext context.Context, resourceTypeID int64) (string, error)
	Add(writeContext context.Context, wanted Configuration, secret string) (Configuration, error)
	Replace(writeContext context.Context, changed Configuration) error
	Remove(writeContext context.Context, identifier int64) error
	RecordDelivery(writeContext context.Context, delivery Delivery) error
	AddReportedDelivery(writeContext context.Context, delivery Delivery, retryCount int) (LogResponse, error)
}

// Recorder writes to the audit log.
type Recorder interface {
	Record(writeContext context.Context, action auditlog.RecordedAction) error
}

// Changing holds the stores that take part in one change, bound to the same transaction.
type Changing struct {
	Webhooks Repository
	Audit    Recorder
}

// Transactor runs one change inside a transaction.
type Transactor interface {
	Within(changeContext context.Context, change func(Changing) error) error
}

// DatabaseTransactor runs webhook changes against a connection pool.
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
			Webhooks: NewStore(querier),
			Audit:    auditlog.NewStore(querier),
		})
	})
}
