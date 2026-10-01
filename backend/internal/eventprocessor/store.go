package eventprocessor

import (
	"context"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// Booking is one row of the events table together with the resource it is on, which every
// sweep needs in order to build a payload.
type Booking struct {
	Identifier       int64
	Title            *string
	Description      *string
	Start            time.Time
	End              time.Time
	OperatingSystem  *string
	ImageURL         *string
	ChecksumURL      *string
	ChecksumType     *string
	CustomParameters *string
	KeycloakID       *string

	ResourceID       int64
	ResourceName     *string
	ResourceSpecs    *string
	ResourceLocation *string
	SiteID           *string
	ResourceTypeName *string
}

// Receiver is an enabled webhook a delivery should go to.
type Receiver struct {
	Identifier int64
	Name       *string
	URL        *string
	Secret     *string
}

// Store reads the rows the sweeps work on.
type Store struct {
	pool postgres.Pool
}

func NewStore(pool postgres.Pool) *Store {
	return &Store{pool: pool}
}

// The resource is joined in rather than loaded per row. The Java service reaches it through a
// lazy association and issues one extra query per booking; the rows it ends up with are the
// same, and one query is easier to reason about.
const bookingColumns = `
	e.id, e.title, e.description, e.start_time, e.end_time, e.operating_system,
	e.image_url, e.checksum_url, e.checksum_type, e.custom_parameters, e.keycloak_id,
	e.resource_id, r.name, r.specs, r.location, r.site_id, t.name
	FROM events e
	JOIN resources r ON r.id = e.resource_id
	LEFT JOIN resource_types t ON t.id = r.type_id`

// StartingBetween returns bookings that begin inside the window and have not been announced.
// With includeAnnounced it also returns those that have, which is what observe mode needs:
// on a database another announcer is working on, most bookings are marked within a minute
// of entering the window.
//
// Both bounds are inclusive, as in the Java query. Note the lower bound: a booking whose start
// is already in the past is never returned, so one created after its own start time is never
// announced at all. That is reproduced here rather than corrected.
func (store *Store) StartingBetween(callContext context.Context, from time.Time, until time.Time,
	includeAnnounced bool) ([]Booking, error) {

	return store.read(callContext, `SELECT `+bookingColumns+`
		WHERE e.deleted = false AND ($3 OR e.start_notified_at IS NULL)
		  AND e.start_time >= $1 AND e.start_time <= $2`, from, until, includeAnnounced)
}

// EndingBetween returns bookings that finished inside the window and have not been announced,
// or, with includeAnnounced, whether or not they have.
func (store *Store) EndingBetween(callContext context.Context, from time.Time, until time.Time,
	includeAnnounced bool) ([]Booking, error) {

	return store.read(callContext, `SELECT `+bookingColumns+`
		WHERE e.deleted = false AND ($3 OR e.end_notified_at IS NULL)
		  AND e.end_time >= $1 AND e.end_time <= $2`, from, until, includeAnnounced)
}

// Cancelled returns every booking the API has soft-deleted, with no time window and no flag.
// They stay eligible until the row is removed, which only this service ever does.
func (store *Store) Cancelled(callContext context.Context) ([]Booking, error) {
	return store.read(callContext, `SELECT `+bookingColumns+` WHERE e.deleted = true`)
}

// No ORDER BY anywhere above, matching the Java queries, so the order within one sweep is
// whatever Postgres returns.
func (store *Store) read(callContext context.Context, query string, arguments ...any) ([]Booking, error) {
	rows, err := store.pool.Query(callContext, query, arguments...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var bookings []Booking
	for rows.Next() {
		var booking Booking
		if err := rows.Scan(&booking.Identifier, &booking.Title, &booking.Description,
			&booking.Start, &booking.End, &booking.OperatingSystem, &booking.ImageURL,
			&booking.ChecksumURL, &booking.ChecksumType, &booking.CustomParameters,
			&booking.KeycloakID, &booking.ResourceID, &booking.ResourceName,
			&booking.ResourceSpecs, &booking.ResourceLocation, &booking.SiteID,
			&booking.ResourceTypeName); err != nil {
			return nil, err
		}
		bookings = append(bookings, booking)
	}
	return bookings, rows.Err()
}

// MarkStartAnnounced records that the start of a booking has been announced.
//
// Java saves the whole entity, so its UPDATE names every mapped column and its @PreUpdate
// callback sets updated_at. Only these two columns actually change value, so only these two
// are written.
func (store *Store) MarkStartAnnounced(callContext context.Context, identifier int64, at time.Time) error {
	_, err := store.pool.Exec(callContext,
		`UPDATE events SET start_notified_at = $2, updated_at = $2 WHERE id = $1`, identifier, at)
	return err
}

// MarkEndAnnounced records that the end of a booking has been announced.
func (store *Store) MarkEndAnnounced(callContext context.Context, identifier int64, at time.Time) error {
	_, err := store.pool.Exec(callContext,
		`UPDATE events SET end_notified_at = $2, updated_at = $2 WHERE id = $1`, identifier, at)
	return err
}

// Purge removes a cancelled booking for good. This is the only statement in the service that
// destroys anything.
func (store *Store) Purge(callContext context.Context, identifier int64) error {
	_, err := store.pool.Exec(callContext, `DELETE FROM events WHERE id = $1`, identifier)
	return err
}

// SSHKeysOf returns every public key the owner of a booking has registered.
func (store *Store) SSHKeysOf(callContext context.Context, userID string) ([]string, error) {
	rows, err := store.pool.Query(callContext,
		`SELECT ssh_key FROM ssh_keys WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	keys := []string{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

// ReceiversFor returns the enabled webhooks that should hear about something happening to a
// resource.
//
// This is not the query the API uses for the same purpose, and the differences are real. It
// matches a webhook configured for the resource, or for the resource's type, or one configured
// for neither — and that last branch ignores site_id entirely, so a site-wide webhook hears
// about bookings in every site, not only its own. It also cannot match a webhook attached to a
// parent resource, because include_sub_resources is not considered.
//
// The join to events comes from the Java query, where it exists only to reach the resource's
// type. It joins on the resource alone, so it matches every booking on that resource, and the
// Java query has no DISTINCT — the SQL really does return each webhook once per booking.
//
// **The DISTINCT here is load-bearing, and it is what keeps this faithful.** Hibernate 6
// removes duplicate entities from a query's results after the fact, so Java sends one delivery
// per webhook however many bookings the resource has. Nothing does that for us. Without
// DISTINCT, a resource with three bookings would be provisioned three times over, and a
// cancellation would send three teardown instructions.
//
// Measured against the running Java service on 2026-09-21 before relying on this: a resource
// with two bookings and two enabled webhooks produced exactly two deliveries.
func (store *Store) ReceiversFor(callContext context.Context, resourceID int64, eventType string) ([]Receiver, error) {
	rows, err := store.pool.Query(callContext, `
		SELECT DISTINCT w.id, w.name, w.url, w.secret
		FROM webhook_configs w
		JOIN events e ON e.resource_id = $1
		JOIN resources r ON r.id = e.resource_id
		WHERE w.enabled = true
		  AND (w.event_type = $2 OR w.event_type = 'ALL')
		  AND (w.resource_id = $1
		       OR w.resource_type_id = r.type_id
		       OR (w.resource_id IS NULL AND w.resource_type_id IS NULL))`,
		resourceID, eventType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var receivers []Receiver
	for rows.Next() {
		var receiver Receiver
		if err := rows.Scan(&receiver.Identifier, &receiver.Name, &receiver.URL,
			&receiver.Secret); err != nil {
			return nil, err
		}
		receivers = append(receivers, receiver)
	}
	return receivers, rows.Err()
}
