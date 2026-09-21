package identity

import (
	"context"

	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// DatabaseKeyTransactor runs changes to the saved keys against a connection pool.
type DatabaseKeyTransactor struct {
	pool postgres.Pool
}

// NewDatabaseKeyTransactor builds a transactor over a pool.
func NewDatabaseKeyTransactor(pool postgres.Pool) *DatabaseKeyTransactor {
	return &DatabaseKeyTransactor{pool: pool}
}

// Within opens a transaction and hands the change a key store bound to it.
func (transactor *DatabaseKeyTransactor) Within(changeContext context.Context,
	change func(KeyRepository) error) error {

	return postgres.WithinTransaction(changeContext, transactor.pool, func(querier postgres.Querier) error {
		return change(NewKeyStore(querier))
	})
}
