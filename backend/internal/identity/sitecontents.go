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

// RemoveBookingsOf marks somebody's bookings deleted, as deleting the person does before
// Keycloak forgets them.
func (contents *DatabaseSiteContents) RemoveBookingsOf(changeContext context.Context, userID string) error {
	_, err := contents.pool.Exec(changeContext,
		`UPDATE events SET deleted = true, updated_at = NOW() WHERE keycloak_id = $1 AND deleted = false`,
		userID)
	if err != nil {
		return fmt.Errorf("deleting the bookings of a person: %w", err)
	}

	return nil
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
