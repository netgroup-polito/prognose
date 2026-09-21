package notification

import (
	"context"
	"fmt"
	"strings"
)

// administratorRoleName is the role the Java service looks for when it announces something
// to administrators. No realm has ever had a role by this name — administrators carry
// global_admin — so the announcement reaches nobody. Keeping the name identical keeps the
// notifications table identical; backend-next-steps.md section 9 describes the fix.
const administratorRoleName = "ADMIN"

// Audience answers who holds a role.
type Audience interface {
	UserIDsWithRole(callContext context.Context, roleName string) []string
}

// Announcer writes notifications to the people who should read them.
type Announcer struct {
	store    *Store
	audience Audience
}

// NewAnnouncer builds an announcer over a store and a directory.
func NewAnnouncer(store *Store, audience Audience) *Announcer {
	return &Announcer{store: store, audience: audience}
}

// ToAdministrators writes one informational notification for every administrator. The
// message and the details are joined with a colon, as the Java service joins them.
func (announcer *Announcer) ToAdministrators(writeContext context.Context, message string, details string) error {
	whole := message
	if details != "" {
		whole = message + ": " + details
	}

	for _, userID := range announcer.audience.UserIDsWithRole(writeContext, administratorRoleName) {
		if _, err := announcer.store.Add(writeContext, userID, whole, "INFO"); err != nil {
			return err
		}
	}

	return nil
}

// Add writes one notification addressed to somebody and returns it as stored.
func (store *Store) Add(writeContext context.Context, userID string, message string,
	notificationType string) (Notification, error) {

	const statement = `
		INSERT INTO notifications (created_at, updated_at, keycloak_id, message, type, read)
		VALUES (NOW(), NOW(), $1, $2, $3, false)
		RETURNING id, message, type, read, created_at, keycloak_id`

	row := store.querier.QueryRow(writeContext, statement, userID, message, notificationType)

	var added Notification
	if err := row.Scan(&added.Identifier, &added.Message, &added.Type, &added.Read,
		&added.CreatedAt, &added.OwnerID); err != nil {
		return Notification{}, fmt.Errorf("writing a notification: %w", err)
	}

	return added, nil
}

// ToPerson writes one notification addressed to somebody. An unknown kind becomes INFO,
// as the Java service does when the name does not match one of its types.
func (announcer *Announcer) ToPerson(writeContext context.Context, userID string,
	message string, kind string) error {

	_, err := announcer.store.Add(writeContext, userID, message, knownKindOr(kind, "INFO"))
	return err
}

// knownKindOr returns the kind if the notification type accepts it, and the fallback
// otherwise. The Java service upper-cases the name before matching it.
func knownKindOr(kind string, fallback string) string {
	switch strings.ToUpper(kind) {
	case "INFO", "SUCCESS", "WARNING", "ERROR":
		return strings.ToUpper(kind)
	default:
		return fallback
	}
}

// FindByIdentifier returns one notification, whoever it belongs to.
func (store *Store) FindByIdentifier(queryContext context.Context, identifier int64) (Notification, error) {
	row := store.querier.QueryRow(queryContext,
		`SELECT id, message, type, read, created_at, keycloak_id FROM notifications WHERE id = $1`,
		identifier)

	var found Notification
	if err := row.Scan(&found.Identifier, &found.Message, &found.Type, &found.Read,
		&found.CreatedAt, &found.OwnerID); err != nil {
		return Notification{}, ErrNotFound
	}

	return found, nil
}

// MarkRead marks one notification as read.
func (store *Store) MarkRead(writeContext context.Context, identifier int64) error {
	if _, err := store.querier.Exec(writeContext,
		`UPDATE notifications SET read = true, updated_at = NOW() WHERE id = $1`, identifier); err != nil {
		return fmt.Errorf("marking a notification as read: %w", err)
	}

	return nil
}

// MarkAllReadFor marks somebody's unread notifications as read and returns their
// identifiers in the order the Java query reads them, newest first, because the audit
// entry repeats that list.
func (store *Store) MarkAllReadFor(writeContext context.Context, keycloakID string) ([]int64, error) {
	rows, err := store.querier.Query(writeContext,
		`SELECT id FROM notifications WHERE keycloak_id = $1 AND read = false
		 ORDER BY created_at DESC`, keycloakID)
	if err != nil {
		return nil, fmt.Errorf("reading the unread notifications: %w", err)
	}
	defer rows.Close()

	identifiers := make([]int64, 0)
	for rows.Next() {
		var identifier int64
		if err := rows.Scan(&identifier); err != nil {
			return nil, fmt.Errorf("reading a notification row: %w", err)
		}
		identifiers = append(identifiers, identifier)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for _, identifier := range identifiers {
		if err := store.MarkRead(writeContext, identifier); err != nil {
			return nil, err
		}
	}

	return identifiers, nil
}

// Remove deletes a notification.
func (store *Store) Remove(writeContext context.Context, identifier int64) error {
	if _, err := store.querier.Exec(writeContext,
		`DELETE FROM notifications WHERE id = $1`, identifier); err != nil {
		return fmt.Errorf("deleting a notification: %w", err)
	}

	return nil
}
