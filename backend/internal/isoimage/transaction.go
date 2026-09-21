package isoimage

import (
	"context"

	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// Repository is everything an image change reads and writes.
type Repository interface {
	Reader
	FindImageByName(queryContext context.Context, name string) (Image, error)
	FindImageByIdentifier(queryContext context.Context, identifier int64) (Image, error)
	AddImage(writeContext context.Context, wanted Image) (Image, error)
	ReplaceImage(writeContext context.Context, changed Image) error
	RemoveImage(writeContext context.Context, identifier int64) (bool, error)
	FindFavourite(queryContext context.Context, identifier int64) (Favourite, error)
	RemoveFavourite(writeContext context.Context, identifier int64) error
}

// Transactor runs one change inside a transaction.
type Transactor interface {
	Within(changeContext context.Context, change func(Repository) error) error
}

// DatabaseTransactor runs image changes against a connection pool.
type DatabaseTransactor struct {
	pool postgres.Pool
}

// NewDatabaseTransactor builds a transactor over a pool.
func NewDatabaseTransactor(pool postgres.Pool) *DatabaseTransactor {
	return &DatabaseTransactor{pool: pool}
}

// Within opens a transaction and hands the change a store bound to it.
func (transactor *DatabaseTransactor) Within(changeContext context.Context, change func(Repository) error) error {
	return postgres.WithinTransaction(changeContext, transactor.pool, func(querier postgres.Querier) error {
		return change(NewStore(querier))
	})
}
