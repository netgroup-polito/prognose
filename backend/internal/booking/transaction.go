package booking

import (
	"context"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/notification"
	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// Repository is everything a booking change reads and writes.
type Repository interface {
	Reader
	Add(writeContext context.Context, wanted Booking, provisioning Provisioning) (Booking, error)
	Replace(writeContext context.Context, changed Booking, provisioning Provisioning) error
	MarkDeleted(writeContext context.Context, identifier int64) error
	FindStoredDetail(queryContext context.Context, identifier int64) (StoredDetail, error)
	FindIsoImage(queryContext context.Context, identifier int64) (IsoImage, error)
	FindFavourite(queryContext context.Context, identifier int64) (Favourite, error)
	AddFavourite(writeContext context.Context, userID string, alias string, imageURL string,
		checksumURL *string) error
	FavouriteExists(queryContext context.Context, userID string, alias string) (bool, error)
}

// Recorder writes to the audit log.
type Recorder interface {
	Record(writeContext context.Context, action auditlog.RecordedAction) error
}

// Announcer writes notifications.
type Announcer interface {
	ToAdministrators(writeContext context.Context, message string, details string) error
}

// Changing holds the stores that take part in one booking change, all bound to the same
// transaction, so that a failure half way leaves nothing behind.
type Changing struct {
	Bookings Repository
	Audit    Recorder
	Announce Announcer
}

// Transactor runs one booking change inside a transaction.
type Transactor interface {
	Within(changeContext context.Context, change func(Changing) error) error
}

// DatabaseTransactor runs booking changes against a connection pool.
type DatabaseTransactor struct {
	pool     postgres.Pool
	audience notification.Audience
}

// NewDatabaseTransactor builds a transactor over a pool.
func NewDatabaseTransactor(pool postgres.Pool, audience notification.Audience) *DatabaseTransactor {
	return &DatabaseTransactor{pool: pool, audience: audience}
}

// Within opens a transaction, hands the change the stores bound to it, and commits when
// the change returns nothing.
func (transactor *DatabaseTransactor) Within(changeContext context.Context, change func(Changing) error) error {
	return postgres.WithinTransaction(changeContext, transactor.pool, func(querier postgres.Querier) error {
		return change(Changing{
			Bookings: NewStore(querier),
			Audit:    auditlog.NewStore(querier),
			Announce: notification.NewAnnouncer(notification.NewStore(querier), transactor.audience),
		})
	})
}
