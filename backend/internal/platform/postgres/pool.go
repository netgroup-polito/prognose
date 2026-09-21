package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const connectTimeout = 15 * time.Second

// Querier is the part of the database connection a store uses. Both a pool and a
// transaction satisfy it, so a store can be handed either: reads take the pool, and the
// stores taking part in one change take the transaction.
type Querier interface {
	Query(queryContext context.Context, query string, arguments ...any) (pgx.Rows, error)
	QueryRow(queryContext context.Context, query string, arguments ...any) pgx.Row
	Exec(execContext context.Context, statement string, arguments ...any) (pgconn.CommandTag, error)
}

// Pool is a set of connections a transaction can be started on.
type Pool interface {
	Querier
	Begin(beginContext context.Context) (pgx.Tx, error)
}

// WithinTransaction runs the change inside one transaction, committing when it returns
// nothing and rolling back otherwise. It is how the service keeps a booking, its audit
// entry and its notifications in one unit, which is what @Transactional does in Java.
func WithinTransaction(changeContext context.Context, pool Pool, change func(Querier) error) error {
	transaction, err := pool.Begin(changeContext)
	if err != nil {
		return fmt.Errorf("starting a transaction: %w", err)
	}

	if err := change(transaction); err != nil {
		_ = transaction.Rollback(changeContext)
		return err
	}

	if err := transaction.Commit(changeContext); err != nil {
		return fmt.Errorf("committing a transaction: %w", err)
	}

	return nil
}

// Connect opens the connection pool and checks that the database answers.
func Connect(startupContext context.Context, connectionString string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(startupContext, connectionString)
	if err != nil {
		return nil, fmt.Errorf("configuring the database pool: %w", err)
	}

	pingContext, cancelPing := context.WithTimeout(startupContext, connectTimeout)
	defer cancelPing()

	if err := pool.Ping(pingContext); err != nil {
		pool.Close()
		return nil, fmt.Errorf("reaching the database: %w", err)
	}

	return pool, nil
}

// AssertExpectedSchema refuses to start when the database is missing a column the service
// reads or writes, and reports every other difference without stopping. A missing column
// means a query cannot work; a column of another type or length usually means the database
// was created from scratch rather than grown the way production's was.
func AssertExpectedSchema(startupContext context.Context, querier Querier, logger *slog.Logger) error {
	actual, err := DescribeSchema(startupContext, querier)
	if err != nil {
		return err
	}

	differences := CompareSchema(ExpectedSchema(), actual)
	if len(differences) == 0 {
		logger.Info("the database schema matches the one recorded from the Java service",
			slog.Int("db.column.count", len(actual)))
		return nil
	}

	missing := 0
	for _, difference := range differences {
		level := slog.LevelWarn
		if difference.Missing {
			level = slog.LevelError
			missing++
		}

		logger.Log(startupContext, level, "the database schema differs from the one recorded in production",
			slog.String("db.column", difference.Column),
			slog.String("db.column.expected", difference.Expectation),
			slog.String("db.column.actual", difference.Reality))
	}

	if missing > 0 {
		return fmt.Errorf("the database is missing %d column(s) the service needs", missing)
	}

	logger.Info("the database differs from production in ways the service tolerates",
		slog.Int("db.column.differences", len(differences)))
	return nil
}
