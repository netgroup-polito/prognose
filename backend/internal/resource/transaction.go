package resource

import (
	"context"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/notification"
	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// Repository is everything a resource change reads and writes.
type Repository interface {
	Reader
	ResourceTypeExists(queryContext context.Context, typeID int64) (bool, error)
	Add(writeContext context.Context, wanted Resource) (Resource, error)
	Replace(writeContext context.Context, changed Resource) error
	SetStatus(writeContext context.Context, identifier int64, status string) error
	Remove(writeContext context.Context, identifier int64) error
	ChildrenOf(queryContext context.Context, identifier int64) ([]Resource, error)
	BookingOwnersAfter(queryContext context.Context, identifier int64, after time.Time) ([]string, int, error)
	RemoveBookingsOf(writeContext context.Context, identifier int64) error
	DetachWebhooks(writeContext context.Context, identifier int64) error
}

// Recorder writes to the audit log.
type Recorder interface {
	Record(writeContext context.Context, action auditlog.RecordedAction) error
}

// Announcer writes notifications, both to the administrators and to one person.
type Announcer interface {
	ToAdministrators(writeContext context.Context, message string, details string) error
	ToPerson(writeContext context.Context, userID string, message string, kind string) error
}

// Changing holds the stores that take part in one change, bound to the same transaction.
type Changing struct {
	Resources Repository
	Audit     Recorder
	Announce  Announcer
}

// Transactor runs one change inside a transaction.
type Transactor interface {
	Within(changeContext context.Context, change func(Changing) error) error
}

// DatabaseTransactor runs resource changes against a connection pool.
type DatabaseTransactor struct {
	pool     postgres.Pool
	audience notification.Audience
}

// NewDatabaseTransactor builds a transactor over a pool.
func NewDatabaseTransactor(pool postgres.Pool, audience notification.Audience) *DatabaseTransactor {
	return &DatabaseTransactor{pool: pool, audience: audience}
}

// Within opens a transaction and hands the change the stores bound to it.
func (transactor *DatabaseTransactor) Within(changeContext context.Context, change func(Changing) error) error {
	return postgres.WithinTransaction(changeContext, transactor.pool, func(querier postgres.Querier) error {
		return change(Changing{
			Resources: NewStore(querier),
			Audit:     auditlog.NewStore(querier),
			Announce:  notification.NewAnnouncer(notification.NewStore(querier), transactor.audience),
		})
	})
}
