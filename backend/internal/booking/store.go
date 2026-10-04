// Package booking serves the endpoints the API publishes under /events. The product and
// the frontend call them bookings; the database table and the URL keep the older name.
package booking

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// ErrNotFound reports that no booking has the requested identifier.
var ErrNotFound = errors.New("event not found")

// ErrResourceNotFound reports that the resource a booking refers to does not exist.
var ErrResourceNotFound = errors.New("resource not found")

// Booking is one reservation of a resource.
type Booking struct {
	Identifier       int64
	Title            *string
	Description      *string
	Start            time.Time
	End              time.Time
	ResourceID       int64
	ResourceName     *string
	ResourceSiteID   *string
	KeycloakID       *string
	CustomParameters *string
}

// BookedResource is what the booking rules need to know about a resource.
type BookedResource struct {
	Identifier int64
	Name       *string
	SiteID     *string
	Status     *string
}

// Provisioning is what a booking records about the operating system to install. The API
// never reads these members back, because the Java mapper does not copy them into a
// response, but they are written and the event processor acts on them.
type Provisioning struct {
	OperatingSystem *string
	ImageURL        *string
	ChecksumURL     *string
	ChecksumType    *string
}

// Store reads bookings from the database.
type Store struct {
	querier postgres.Querier
}

// NewStore builds a store over a connection pool or a transaction.
func NewStore(querier postgres.Querier) *Store {
	return &Store{querier: querier}
}

// selectBookings reads the events table alone, with no ordering. The Java queries name
// only that table too, and Hibernate fetches the resource of each row afterwards; joining
// here would let the planner reorder the rows and return the same bookings in a different
// sequence. Deleted bookings are excluded, as every Java query does.
const selectBookings = `
	SELECT id, title, description, start_time, end_time, resource_id, keycloak_id, custom_parameters
	FROM events
	WHERE deleted = false`

// selectBookingsOfSites joins the resources table, matching the two Java queries that
// filter by site and join it as well.
const selectBookingsOfSites = `
	SELECT event.id, event.title, event.description, event.start_time, event.end_time,
	       event.resource_id, event.keycloak_id, event.custom_parameters
	FROM events event
	JOIN resources resource ON resource.id = event.resource_id
	WHERE event.deleted = false`

// ListActive returns every booking that has not been deleted.
func (store *Store) ListActive(queryContext context.Context) ([]Booking, error) {
	return store.list(queryContext, selectBookings)
}

// ListBySites returns the bookings of resources in the given sites.
func (store *Store) ListBySites(queryContext context.Context, siteIDs []string) ([]Booking, error) {
	return store.list(queryContext, selectBookingsOfSites+` AND resource.site_id = ANY($1)`, siteIDs)
}

// ListBySite returns the bookings of resources in one site.
func (store *Store) ListBySite(queryContext context.Context, siteID string) ([]Booking, error) {
	return store.list(queryContext, selectBookingsOfSites+` AND resource.site_id = $1`, siteID)
}

// ListByResource returns the bookings of one resource.
func (store *Store) ListByResource(queryContext context.Context, resourceID int64) ([]Booking, error) {
	return store.list(queryContext, selectBookings+` AND resource_id = $1`, resourceID)
}

// ListByOwner returns the bookings somebody owns.
func (store *Store) ListByOwner(queryContext context.Context, keycloakID string) ([]Booking, error) {
	return store.list(queryContext, selectBookings+` AND keycloak_id = $1`, keycloakID)
}

// ListOverlapping returns the bookings that take up any part of the period: those that
// start before it ends and end after it starts. Both bounds include the instant itself, so
// every booking that starts inside the period is still returned, as before.
//
// The Java query matched on the start alone, so a booking that began before the period and
// was still running in it was left out: the calendar did not show a long booking until it
// was scrolled back to the month the booking started in.
func (store *Store) ListOverlapping(queryContext context.Context, from time.Time, until time.Time) ([]Booking, error) {
	return store.list(queryContext,
		selectBookings+` AND start_time <= $2 AND end_time >= $1`, from, until)
}

// FindByIdentifier returns one booking, deleted ones included, because the Java service
// reads it with findById and then checks access.
func (store *Store) FindByIdentifier(queryContext context.Context, identifier int64) (Booking, error) {
	const query = `
		SELECT id, title, description, start_time, end_time, resource_id, keycloak_id, custom_parameters
		FROM events
		WHERE id = $1`

	found, err := store.list(queryContext, query, identifier)
	if err != nil {
		return Booking{}, err
	}
	if len(found) == 0 {
		return Booking{}, ErrNotFound
	}

	return found[0], nil
}

// FindResource returns what the booking rules need about a resource.
func (store *Store) FindResource(queryContext context.Context, resourceID int64) (BookedResource, error) {
	row := store.querier.QueryRow(queryContext,
		`SELECT id, name, site_id, status FROM resources WHERE id = $1`, resourceID)

	var resource BookedResource
	if err := row.Scan(&resource.Identifier, &resource.Name, &resource.SiteID, &resource.Status); err != nil {
		return BookedResource{}, ErrResourceNotFound
	}

	return resource, nil
}

// Add writes a new booking and returns it as stored, so that the answer carries the
// identifier the database assigned.
func (store *Store) Add(writeContext context.Context, wanted Booking, provisioning Provisioning) (Booking, error) {
	const statement = `
		INSERT INTO events (created_at, updated_at, title, description, start_time, end_time,
		                    resource_id, keycloak_id, custom_parameters, deleted,
		                    operating_system, image_url, checksum_url, checksum_type)
		VALUES (NOW(), NOW(), $1, $2, $3, $4, $5, $6, $7, false, $8, $9, $10, $11)
		RETURNING id`

	row := store.querier.QueryRow(writeContext, statement, wanted.Title, wanted.Description,
		wanted.Start, wanted.End, wanted.ResourceID, wanted.KeycloakID, wanted.CustomParameters,
		provisioning.OperatingSystem, provisioning.ImageURL, provisioning.ChecksumURL,
		provisioning.ChecksumType)

	if err := row.Scan(&wanted.Identifier); err != nil {
		return Booking{}, fmt.Errorf("writing a booking: %w", err)
	}

	return wanted, nil
}

// Replace writes the changed members of a booking back.
func (store *Store) Replace(writeContext context.Context, changed Booking, provisioning Provisioning) error {
	const statement = `
		UPDATE events
		SET updated_at = NOW(), title = $2, description = $3, start_time = $4, end_time = $5,
		    resource_id = $6, keycloak_id = $7, custom_parameters = $8,
		    operating_system = $9, image_url = $10, checksum_url = $11, checksum_type = $12
		WHERE id = $1`

	_, err := store.querier.Exec(writeContext, statement, changed.Identifier, changed.Title,
		changed.Description, changed.Start, changed.End, changed.ResourceID, changed.KeycloakID,
		changed.CustomParameters, provisioning.OperatingSystem, provisioning.ImageURL,
		provisioning.ChecksumURL, provisioning.ChecksumType)
	if err != nil {
		return fmt.Errorf("updating a booking: %w", err)
	}

	return nil
}

// MarkDeleted flags a booking for the event processor, which sends the webhook and then
// removes the row. The Java service does the same rather than deleting it here.
func (store *Store) MarkDeleted(writeContext context.Context, identifier int64) error {
	_, err := store.querier.Exec(writeContext,
		`UPDATE events SET deleted = true, updated_at = NOW() WHERE id = $1`, identifier)
	if err != nil {
		return fmt.Errorf("marking a booking as deleted: %w", err)
	}

	return nil
}

// StoredDetail is what a booking holds beyond the members the API returns: the image to
// install and the flags the event processor keeps. An update needs it to leave those alone
// and to write the same audit text Java writes.
type StoredDetail struct {
	Provisioning    Provisioning
	Deleted         bool
	StartNotifiedAt *time.Time
	EndNotifiedAt   *time.Time
}

// FindStoredDetail returns the members of a booking the API never shows.
func (store *Store) FindStoredDetail(queryContext context.Context, identifier int64) (StoredDetail, error) {
	row := store.querier.QueryRow(queryContext,
		`SELECT operating_system, image_url, checksum_url, checksum_type,
		        deleted, start_notified_at, end_notified_at
		 FROM events WHERE id = $1`, identifier)

	var detail StoredDetail
	if err := row.Scan(&detail.Provisioning.OperatingSystem, &detail.Provisioning.ImageURL,
		&detail.Provisioning.ChecksumURL, &detail.Provisioning.ChecksumType,
		&detail.Deleted, &detail.StartNotifiedAt, &detail.EndNotifiedAt); err != nil {
		return StoredDetail{}, ErrNotFound
	}

	return detail, nil
}

// HasConflict reports whether the resource, any of its ancestors, or any of its
// descendants is booked during the period. The Java service walks the parents one by one
// and then collects every sub-resource; the set of resources checked is the same.
func (store *Store) HasConflict(queryContext context.Context, resourceID int64,
	start time.Time, end time.Time, exceptBooking *int64) (bool, error) {

	const query = `
		WITH RECURSIVE ancestors AS (
			SELECT id, parent_id FROM resources WHERE id = $1
			UNION ALL
			SELECT parent.id, parent.parent_id
			FROM resources parent JOIN ancestors ON parent.id = ancestors.parent_id
		), descendants AS (
			SELECT id FROM resources WHERE id = $1
			UNION ALL
			SELECT child.id FROM resources child JOIN descendants ON child.parent_id = descendants.id
		), related AS (
			SELECT id FROM ancestors UNION SELECT id FROM descendants
		)
		SELECT EXISTS (
			SELECT 1 FROM events event
			WHERE event.resource_id IN (SELECT id FROM related)
			  AND event.deleted = false
			  AND ((event.start_time <= $3 AND event.end_time >= $2)
			    OR (event.start_time >= $2 AND event.start_time <= $3)
			    OR (event.end_time >= $2 AND event.end_time <= $3))
			  AND ($4::bigint IS NULL OR event.id <> $4)
		)`

	row := store.querier.QueryRow(queryContext, query, resourceID, start, end, exceptBooking)

	var conflicts bool
	if err := row.Scan(&conflicts); err != nil {
		return false, fmt.Errorf("checking for conflicting bookings: %w", err)
	}

	return conflicts, nil
}

func (store *Store) list(queryContext context.Context, query string, arguments ...any) ([]Booking, error) {
	rows, err := store.querier.Query(queryContext, query, arguments...)
	if err != nil {
		return nil, fmt.Errorf("listing bookings: %w", err)
	}
	defer rows.Close()

	bookings := make([]Booking, 0)
	for rows.Next() {
		var found Booking

		if err := rows.Scan(&found.Identifier, &found.Title, &found.Description, &found.Start,
			&found.End, &found.ResourceID, &found.KeycloakID, &found.CustomParameters); err != nil {
			return nil, fmt.Errorf("reading a booking row: %w", err)
		}

		bookings = append(bookings, found)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return bookings, store.attachResources(queryContext, bookings)
}

// attachResources fills in the name and the site of the resource each booking refers to,
// the way Hibernate loads the relation after the query that drives the answer.
func (store *Store) attachResources(queryContext context.Context, bookings []Booking) error {
	if len(bookings) == 0 {
		return nil
	}

	wanted := make([]int64, 0, len(bookings))
	seen := map[int64]bool{}
	for _, found := range bookings {
		if !seen[found.ResourceID] {
			seen[found.ResourceID] = true
			wanted = append(wanted, found.ResourceID)
		}
	}

	rows, err := store.querier.Query(queryContext,
		`SELECT id, name, site_id FROM resources WHERE id = ANY($1)`, wanted)
	if err != nil {
		return fmt.Errorf("reading the resources of bookings: %w", err)
	}
	defer rows.Close()

	names := map[int64]*string{}
	sites := map[int64]*string{}
	for rows.Next() {
		var identifier int64
		var name, siteID *string

		if err := rows.Scan(&identifier, &name, &siteID); err != nil {
			return fmt.Errorf("reading a resource row: %w", err)
		}
		names[identifier] = name
		sites[identifier] = siteID
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for index := range bookings {
		bookings[index].ResourceName = names[bookings[index].ResourceID]
		bookings[index].ResourceSiteID = sites[bookings[index].ResourceID]
	}

	return nil
}
