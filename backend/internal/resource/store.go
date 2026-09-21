package resource

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// ErrNotFound reports that no resource has the requested identifier.
var ErrNotFound = errors.New("resource not found")

// Resource is a bookable thing, with the details the API reports about it.
type Resource struct {
	Identifier     int64
	Name           *string
	ParentID       *int64
	ParentName     *string
	Specifications *string
	Location       *string
	Status         *string
	TypeID         *int64
	SiteID         *string
	TypeName       *string
	TypeColour     *string
}

// Store reads resources from the database.
type Store struct {
	querier postgres.Querier
}

// NewStore builds a store over a connection pool or a transaction.
func NewStore(querier postgres.Querier) *Store {
	return &Store{querier: querier}
}

// selectResources reads from the resources table alone, with no ordering and no joins.
// The Java queries name one table as well, and Hibernate fetches the type and the parent
// of each row afterwards. Neither service sorts, so the order of the answer is the order
// the database returns, and a join here would let the planner reorder the rows and
// produce a different answer from the same data.
const selectResources = `
	SELECT id, name, parent_id, specs, location, status, type_id, site_id
	FROM resources`

// ListAll returns every resource.
func (store *Store) ListAll(queryContext context.Context) ([]Resource, error) {
	return store.list(queryContext, selectResources)
}

// ListBySites returns the resources of the given sites.
func (store *Store) ListBySites(queryContext context.Context, siteIDs []string) ([]Resource, error) {
	return store.list(queryContext, selectResources+` WHERE site_id = ANY($1)`, siteIDs)
}

// ListBySite returns the resources of one site.
func (store *Store) ListBySite(queryContext context.Context, siteID string) ([]Resource, error) {
	return store.list(queryContext, selectResources+` WHERE site_id = $1`, siteID)
}

// ListBySitesAndStatus returns the resources of the given sites in one state.
func (store *Store) ListBySitesAndStatus(queryContext context.Context, siteIDs []string, status string) ([]Resource, error) {
	return store.list(queryContext, selectResources+` WHERE site_id = ANY($1) AND status = $2`, siteIDs, status)
}

// ListBySitesAndType returns the resources of the given sites of one type.
func (store *Store) ListBySitesAndType(queryContext context.Context, siteIDs []string, typeID int64) ([]Resource, error) {
	return store.list(queryContext, selectResources+` WHERE site_id = ANY($1) AND type_id = $2`, siteIDs, typeID)
}

// Search reproduces the Java repository method
// findBySiteIdInAndNameContainingOrSpecsContainingOrLocationContaining. Spring Data reads
// that name as (site IN sites AND name LIKE …) OR specs LIKE … OR location LIKE …, because
// AND binds tighter than OR, so the site restriction covers only the name. A resource in
// another site is returned when its specifications or its location match. The defect is
// reproduced on purpose and recorded in RECORDED-BEHAVIOUR.md.
func (store *Store) Search(queryContext context.Context, siteIDs []string, query string) ([]Resource, error) {
	pattern := "%" + query + "%"

	return store.list(queryContext, selectResources+`
		WHERE (site_id = ANY($1) AND name LIKE $2)
		   OR specs LIKE $2
		   OR location LIKE $2`, siteIDs, pattern)
}

// FindByIdentifier returns one resource, or ErrNotFound.
func (store *Store) FindByIdentifier(queryContext context.Context, identifier int64) (Resource, error) {
	found, err := store.list(queryContext, selectResources+` WHERE id = $1`, identifier)
	if err != nil {
		return Resource{}, err
	}
	if len(found) == 0 {
		return Resource{}, ErrNotFound
	}

	return found[0], nil
}

func (store *Store) list(queryContext context.Context, query string, arguments ...any) ([]Resource, error) {
	rows, err := store.querier.Query(queryContext, query, arguments...)
	if err != nil {
		return nil, fmt.Errorf("listing resources: %w", err)
	}
	defer rows.Close()

	resources := make([]Resource, 0)
	for rows.Next() {
		var found Resource

		if err := rows.Scan(&found.Identifier, &found.Name, &found.ParentID, &found.Specifications,
			&found.Location, &found.Status, &found.TypeID, &found.SiteID); err != nil {
			return nil, fmt.Errorf("reading a resource row: %w", err)
		}

		resources = append(resources, found)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := store.attachTypes(queryContext, resources); err != nil {
		return nil, err
	}
	if err := store.attachParentNames(queryContext, resources); err != nil {
		return nil, err
	}

	return resources, nil
}

func (store *Store) attachTypes(queryContext context.Context, resources []Resource) error {
	wanted := gatherIdentifiers(resources, func(found Resource) *int64 { return found.TypeID })
	if len(wanted) == 0 {
		return nil
	}

	rows, err := store.querier.Query(queryContext,
		`SELECT id, name, color FROM resource_types WHERE id = ANY($1)`, wanted)
	if err != nil {
		return fmt.Errorf("reading the types of resources: %w", err)
	}
	defer rows.Close()

	names := map[int64]*string{}
	colours := map[int64]*string{}
	for rows.Next() {
		var identifier int64
		var name, colour *string

		if err := rows.Scan(&identifier, &name, &colour); err != nil {
			return fmt.Errorf("reading a resource type row: %w", err)
		}
		names[identifier] = name
		colours[identifier] = colour
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for index := range resources {
		if resources[index].TypeID != nil {
			resources[index].TypeName = names[*resources[index].TypeID]
			resources[index].TypeColour = colours[*resources[index].TypeID]
		}
	}

	return nil
}

func (store *Store) attachParentNames(queryContext context.Context, resources []Resource) error {
	wanted := gatherIdentifiers(resources, func(found Resource) *int64 { return found.ParentID })
	if len(wanted) == 0 {
		return nil
	}

	rows, err := store.querier.Query(queryContext, `SELECT id, name FROM resources WHERE id = ANY($1)`, wanted)
	if err != nil {
		return fmt.Errorf("reading the parents of resources: %w", err)
	}
	defer rows.Close()

	names := map[int64]*string{}
	for rows.Next() {
		var identifier int64
		var name *string

		if err := rows.Scan(&identifier, &name); err != nil {
			return fmt.Errorf("reading a parent resource row: %w", err)
		}
		names[identifier] = name
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for index := range resources {
		if resources[index].ParentID != nil {
			resources[index].ParentName = names[*resources[index].ParentID]
		}
	}

	return nil
}

func gatherIdentifiers(resources []Resource, identifierOf func(Resource) *int64) []int64 {
	seen := map[int64]bool{}
	gathered := make([]int64, 0, len(resources))

	for _, found := range resources {
		identifier := identifierOf(found)
		if identifier != nil && !seen[*identifier] {
			seen[*identifier] = true
			gathered = append(gathered, *identifier)
		}
	}

	return gathered
}

// ResourceTypeExists reports whether a resource type with this identifier exists.
func (store *Store) ResourceTypeExists(queryContext context.Context, typeID int64) (bool, error) {
	row := store.querier.QueryRow(queryContext,
		`SELECT EXISTS (SELECT 1 FROM resource_types WHERE id = $1)`, typeID)

	var exists bool
	if err := row.Scan(&exists); err != nil {
		return false, fmt.Errorf("looking for a resource type: %w", err)
	}

	return exists, nil
}

// Add writes a new resource and returns it with the identifier the database assigned.
func (store *Store) Add(writeContext context.Context, wanted Resource) (Resource, error) {
	const statement = `
		INSERT INTO resources (created_at, updated_at, name, specs, location, status, type_id, site_id, parent_id)
		VALUES (NOW(), NOW(), $1, $2, $3, $4, $5, $6, $7)
		RETURNING id`

	row := store.querier.QueryRow(writeContext, statement, wanted.Name, wanted.Specifications,
		wanted.Location, wanted.Status, wanted.TypeID, wanted.SiteID, wanted.ParentID)

	if err := row.Scan(&wanted.Identifier); err != nil {
		return Resource{}, fmt.Errorf("writing a resource: %w", err)
	}

	return wanted, nil
}

// Replace writes every member of a resource back. The Java service builds a fresh entity
// from the payload and keeps only the identifier, so a member the payload leaves out is
// cleared rather than kept.
func (store *Store) Replace(writeContext context.Context, changed Resource) error {
	const statement = `
		UPDATE resources
		SET updated_at = NOW(), name = $2, specs = $3, location = $4, status = $5,
		    type_id = $6, site_id = $7, parent_id = $8
		WHERE id = $1`

	_, err := store.querier.Exec(writeContext, statement, changed.Identifier, changed.Name,
		changed.Specifications, changed.Location, changed.Status, changed.TypeID,
		changed.SiteID, changed.ParentID)
	if err != nil {
		return fmt.Errorf("updating a resource: %w", err)
	}

	return nil
}

// SetStatus writes only the status of a resource.
func (store *Store) SetStatus(writeContext context.Context, identifier int64, status string) error {
	_, err := store.querier.Exec(writeContext,
		`UPDATE resources SET updated_at = NOW(), status = $2 WHERE id = $1`, identifier, status)
	if err != nil {
		return fmt.Errorf("updating the status of a resource: %w", err)
	}

	return nil
}

// Remove deletes a resource.
func (store *Store) Remove(writeContext context.Context, identifier int64) error {
	if _, err := store.querier.Exec(writeContext,
		`DELETE FROM resources WHERE id = $1`, identifier); err != nil {
		return fmt.Errorf("deleting a resource: %w", err)
	}

	return nil
}

// ChildrenOf lists the resources whose parent is this one.
func (store *Store) ChildrenOf(queryContext context.Context, identifier int64) ([]Resource, error) {
	return store.list(queryContext, selectResources+` WHERE parent_id = $1`, identifier)
}

// BookingOwnersAfter lists, without repetition, the people whose bookings of this resource
// end after the given instant, and how many bookings the resource has in total. The Java
// service reads every booking of the resource and picks the future ones out of it.
func (store *Store) BookingOwnersAfter(queryContext context.Context, identifier int64,
	after time.Time) ([]string, int, error) {

	rows, err := store.querier.Query(queryContext,
		`SELECT keycloak_id, end_time FROM events WHERE resource_id = $1`, identifier)
	if err != nil {
		return nil, 0, fmt.Errorf("reading the bookings of a resource: %w", err)
	}
	defer rows.Close()

	owners := make([]string, 0)
	alreadyListed := map[string]bool{}
	total := 0

	for rows.Next() {
		var owner *string
		var endsAt time.Time

		if err := rows.Scan(&owner, &endsAt); err != nil {
			return nil, 0, fmt.Errorf("reading a booking row: %w", err)
		}
		total++

		if owner == nil || !endsAt.After(after) || alreadyListed[*owner] {
			continue
		}
		alreadyListed[*owner] = true
		owners = append(owners, *owner)
	}

	return owners, total, rows.Err()
}

// RemoveBookingsOf deletes every booking of a resource, as the Java service does before it
// deletes the resource. These are removed outright rather than marked deleted.
func (store *Store) RemoveBookingsOf(writeContext context.Context, identifier int64) error {
	if _, err := store.querier.Exec(writeContext,
		`DELETE FROM events WHERE resource_id = $1`, identifier); err != nil {
		return fmt.Errorf("deleting the bookings of a resource: %w", err)
	}

	return nil
}

// DetachWebhooks removes the logs that name a resource and clears the resource from the
// webhook configurations that point at it, which is what the Java service does before it
// deletes the resource.
func (store *Store) DetachWebhooks(writeContext context.Context, identifier int64) error {
	if _, err := store.querier.Exec(writeContext,
		`DELETE FROM webhook_logs WHERE resource_id = $1`, identifier); err != nil {
		return fmt.Errorf("deleting the webhook logs of a resource: %w", err)
	}

	if _, err := store.querier.Exec(writeContext,
		`UPDATE webhook_configs SET resource_id = NULL, updated_at = NOW() WHERE resource_id = $1`,
		identifier); err != nil {
		return fmt.Errorf("detaching the webhooks of a resource: %w", err)
	}

	return nil
}
