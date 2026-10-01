package identity

import (
	"context"
	"fmt"

	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// DatabaseSiteContents empties a site of the rows the database holds for it. Deleting a
// site means deleting its bookings, then its resources, then its resource types, in that
// order, because each one refers to the next.
type DatabaseSiteContents struct {
	pool postgres.Pool
}

// NewDatabaseSiteContents builds it over a pool.
func NewDatabaseSiteContents(pool postgres.Pool) *DatabaseSiteContents {
	return &DatabaseSiteContents{pool: pool}
}

// RemoveBookingsOf marks somebody's bookings deleted and then runs forget, which is where
// Keycloak is told to remove the person. Both happen in one transaction that commits only if
// forget succeeds.
//
// The Java service marks the bookings first and commits whatever Keycloak answers, because its
// Keycloak call reports failure by returning false rather than throwing. A refused removal
// then leaves the person in the realm with every booking of theirs cancelled, and the event
// processor sends teardown instructions for all of them. That matters most where the service
// holds a Keycloak client that may only read, as a deployment sharing another's database
// does: every attempt to remove somebody would be refused, and would cancel their bookings.
func (contents *DatabaseSiteContents) RemoveBookingsOf(changeContext context.Context, userID string,
	forget func(context.Context) error) error {

	return postgres.WithinTransaction(changeContext, contents.pool, func(querier postgres.Querier) error {
		if _, err := querier.Exec(changeContext,
			`UPDATE events SET deleted = true, updated_at = NOW() WHERE keycloak_id = $1 AND deleted = false`,
			userID); err != nil {
			return fmt.Errorf("deleting the bookings of a person: %w", err)
		}

		return forget(changeContext)
	})
}

// EmptySite removes everything the database holds for a site.
func (contents *DatabaseSiteContents) EmptySite(changeContext context.Context, siteID string,
	callerID string) error {

	return postgres.WithinTransaction(changeContext, contents.pool, func(querier postgres.Querier) error {
		statements := []string{
			`DELETE FROM events WHERE resource_id IN (SELECT id FROM resources WHERE site_id = $1)`,
			`DELETE FROM webhook_logs WHERE resource_id IN (SELECT id FROM resources WHERE site_id = $1)`,
			`UPDATE webhook_configs SET resource_id = NULL, updated_at = NOW()
			 WHERE resource_id IN (SELECT id FROM resources WHERE site_id = $1)`,
			`UPDATE resources SET parent_id = NULL WHERE site_id = $1`,
			`DELETE FROM resources WHERE site_id = $1`,
			`DELETE FROM webhook_configs WHERE resource_type_id IN
			 (SELECT id FROM resource_types WHERE site_id = $1)`,
			`DELETE FROM resource_types WHERE site_id = $1`,
		}

		for _, statement := range statements {
			if _, err := querier.Exec(changeContext, statement, siteID); err != nil {
				return fmt.Errorf("emptying a site: %w", err)
			}
		}

		return nil
	})
}
