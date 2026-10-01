package notification

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/javatext"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// markAsRead marks one of the caller's own notifications as read. A notification that
// belongs to somebody else is answered the same way as one that does not exist, because
// the Java service filters on the owner before it maps the result.
func (feature *Feature) markAsRead(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	var updated Response
	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		found, err := workspace.Notifications.FindByIdentifier(request.Context(), identifier)
		if err != nil {
			return err
		}

		if found.OwnerID == nil || *found.OwnerID != caller.Subject {
			return ErrNotFound
		}

		if err := workspace.Notifications.MarkRead(request.Context(), identifier); err != nil {
			return err
		}
		found.Read = true

		if err := workspace.Audit.Record(request.Context(), auditlog.RecordedAction{
			Kind:       auditlog.KindUser,
			Action:     auditlog.ActionUpdate,
			EntityType: "NOTIFICATION",
			EntityID:   javatext.Identifier(identifier),
			Details:    "User: " + caller.Subject + " marked notification as read",
		}); err != nil {
			return err
		}

		updated = describe(found)
		return nil
	})

	if errors.Is(err, ErrNotFound) {
		wire.WriteStatusOnly(responseWriter, http.StatusNotFound)
		return
	}
	if err != nil {
		feature.logger.Error("marking a notification as read failed",
			slog.String("error.message", err.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, updated)
}

func (feature *Feature) markAllAsRead(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		marked, err := workspace.Notifications.MarkAllReadFor(request.Context(), caller.Subject)
		if err != nil {
			return err
		}

		return workspace.Audit.Record(request.Context(), auditlog.RecordedAction{
			Kind:       auditlog.KindUser,
			Action:     auditlog.ActionUpdate,
			EntityType: "NOTIFICATION",
			Details: "User: " + caller.Subject + " marked all notification as read (notification ids: " +
				javaListOf(marked) + ")",
		})
	})
	if err != nil {
		feature.logger.Error("marking every notification as read failed",
			slog.String("error.message", err.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK,
		wire.NewAPIResponse(true, "All notifications marked as read"))
}

func (feature *Feature) deleteNotification(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		found, err := workspace.Notifications.FindByIdentifier(request.Context(), identifier)
		if err != nil {
			return err
		}

		if found.OwnerID == nil || *found.OwnerID != caller.Subject {
			return ErrNotFound
		}

		if err := workspace.Notifications.Remove(request.Context(), identifier); err != nil {
			return err
		}

		return workspace.Audit.Record(request.Context(), auditlog.RecordedAction{
			Kind:       auditlog.KindUser,
			Action:     auditlog.ActionDelete,
			EntityType: "NOTIFICATION",
			EntityID:   javatext.Identifier(identifier),
			Details: "User: " + caller.Subject + " deleted notification " +
				javatext.Identifier(identifier),
		})
	})

	switch {
	case errors.Is(err, ErrNotFound):
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, "Notification not found or access denied"))
	case err != nil:
		feature.logger.Error("deleting a notification failed", slog.String("error.message", err.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
	default:
		_ = wire.WriteJSON(responseWriter, http.StatusOK,
			wire.NewAPIResponse(true, "Notification deleted successfully"))
	}
}

// sendNotification is unreachable. Spring guards it with @PreAuthorize, which reads the
// SecurityContext, and this application never puts anything there: it reads the token off
// the request itself. The check therefore fails for everybody, including a global
// administrator with a valid token, and the answer is always the same 500. Measured against
// the Java service on 2026-09-19. The fix is to check the caller's roles from the token, as
// every other endpoint does.
func (feature *Feature) sendNotification(responseWriter http.ResponseWriter, request *http.Request) {
	parameters := request.URL.Query()

	for _, required := range []string{"userId", "message"} {
		if parameters.Get(required) == "" {
			web.WriteMissingParameterFailure(responseWriter, required, "String")
			return
		}
	}

	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false,
		"An unexpected error occurred: An Authentication object was not found in the SecurityContext"))
}

// javaListOf writes a list of numbers the way java.util.LinkedList.toString does, which is
// what the audit entry for marking everything as read carries.
func javaListOf(identifiers []int64) string {
	written := make([]string, 0, len(identifiers))
	for _, identifier := range identifiers {
		written = append(written, javatext.Identifier(identifier))
	}

	return "[" + strings.Join(written, ", ") + "]"
}
