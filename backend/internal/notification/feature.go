// Package notification serves the endpoints under /notifications.
package notification

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// Notification is one message addressed to somebody.
type Notification struct {
	Identifier int64
	Message    *string
	Type       *string
	Read       bool
	CreatedAt  *time.Time
	OwnerID    *string
}

// ErrNotFound reports that no notification has the requested identifier.
var ErrNotFound = errors.New("notification not found")

// Response is one notification as the API returns it, in the order the Java DTO declares
// its members. The read flag is a plain boolean in Java, so it is always written.
type Response struct {
	Identifier int64                 `json:"id"`
	Message    *string               `json:"message,omitempty"`
	Type       *string               `json:"type,omitempty"`
	Read       bool                  `json:"read"`
	CreatedAt  *wire.UTCMilliseconds `json:"createdAt,omitempty"`
}

// Reader reads notifications from storage.
type Reader interface {
	ListForOwner(queryContext context.Context, keycloakID string, unreadOnly bool) ([]Notification, error)
	CountUnread(queryContext context.Context, keycloakID string) (int, error)
}

// Store reads notifications from the database.
type Store struct {
	querier postgres.Querier
}

// NewStore builds a store over a connection pool or a transaction.
func NewStore(querier postgres.Querier) *Store {
	return &Store{querier: querier}
}

// ListForOwner returns somebody's notifications, newest first, as the Java queries order them.
func (store *Store) ListForOwner(queryContext context.Context, keycloakID string, unreadOnly bool) ([]Notification, error) {
	query := `
		SELECT id, message, type, read, created_at
		FROM notifications
		WHERE keycloak_id = $1`
	if unreadOnly {
		query += ` AND read = false`
	}
	query += ` ORDER BY created_at DESC`

	rows, err := store.querier.Query(queryContext, query, keycloakID)
	if err != nil {
		return nil, fmt.Errorf("listing notifications: %w", err)
	}
	defer rows.Close()

	notifications := make([]Notification, 0)
	for rows.Next() {
		var found Notification

		if err := rows.Scan(&found.Identifier, &found.Message, &found.Type, &found.Read,
			&found.CreatedAt); err != nil {
			return nil, fmt.Errorf("reading a notification row: %w", err)
		}

		notifications = append(notifications, found)
	}

	return notifications, rows.Err()
}

// CountUnread returns how many notifications somebody has not read.
func (store *Store) CountUnread(queryContext context.Context, keycloakID string) (int, error) {
	row := store.querier.QueryRow(queryContext,
		`SELECT count(*) FROM notifications WHERE keycloak_id = $1 AND read = false`, keycloakID)

	var unread int
	if err := row.Scan(&unread); err != nil {
		return 0, fmt.Errorf("counting unread notifications: %w", err)
	}

	return unread, nil
}

// Feature serves the notification endpoints.
type Feature struct {
	store      Reader
	changes    Transactor
	signatures SignatureChecker
	people     PersonChecker
	logger     *slog.Logger

	// Set in observe mode. See OnlyLogCallbacks.
	callbacksOnlyLogged bool
}

// NewFeature builds the feature from what it reads and what it changes.
func NewFeature(store Reader, changes Transactor, signatures SignatureChecker,
	people PersonChecker, logger *slog.Logger) *Feature {

	return &Feature{
		store:      store,
		changes:    changes,
		signatures: signatures,
		people:     people,
		logger:     logger,
	}
}

// OnlyLogCallbacks makes the endpoint provisioners call to notify somebody check the call and
// write it to the service's log, without adding a notification. It is for observe mode, where
// the people are another deployment's: a test provisioner reporting that a machine is ready
// would otherwise tell a real user about a machine that is not theirs.
func (feature *Feature) OnlyLogCallbacks() {
	feature.callbacksOnlyLogged = true
}

// Register mounts the notification routes. The fixed path comes before the one with a
// placeholder so that mark-all-read is not read as a notification identifier.
func (feature *Feature) Register(router web.Router) {
	router.Get("/notifications", feature.listMyNotifications)
	router.Get("/notifications/unread-count", feature.countMyUnreadNotifications)
	router.Patch("/notifications/mark-all-read", feature.markAllAsRead)
	router.Patch("/notifications/{id}/mark-read", feature.markAsRead)
	router.Delete("/notifications/{id}", feature.deleteNotification)
	router.Post("/notifications/send", feature.sendNotification)
	router.Post("/notifications/webhook", feature.receiveNotification)
}

func (feature *Feature) listMyNotifications(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	unreadOnly, ok := readBoolean(responseWriter, request.URL.Query().Get("unreadOnly"), "unreadOnly")
	if !ok {
		return
	}

	notifications, err := feature.store.ListForOwner(request.Context(), caller.Subject, unreadOnly)
	if err != nil {
		feature.logger.Error("listing notifications failed", slog.String("error.message", err.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	responses := make([]Response, 0, len(notifications))
	for _, found := range notifications {
		responses = append(responses, describe(found))
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, responses)
}

func (feature *Feature) countMyUnreadNotifications(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	unread, err := feature.store.CountUnread(request.Context(), caller.Subject)
	if err != nil {
		feature.logger.Error("counting notifications failed", slog.String("error.message", err.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, unread)
}

func describe(found Notification) Response {
	response := Response{
		Identifier: found.Identifier,
		Message:    found.Message,
		Type:       found.Type,
		Read:       found.Read,
	}

	if found.CreatedAt != nil {
		createdAt := wire.NewUTCMilliseconds(*found.CreatedAt)
		response.CreatedAt = &createdAt
	}

	return response
}

func readBoolean(responseWriter http.ResponseWriter, rawValue string, name string) (bool, bool) {
	switch rawValue {
	case "":
		return false, true
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		web.WriteBooleanConversionFailure(responseWriter, rawValue, name)
		return false, false
	}
}
