package notification

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// NotificationRequest is a notification a receiver asks the service to write. The caller
// proves who they are with a signature over the exact bytes they sent, checked against the
// secret of the webhook they name; there is no token on this endpoint.
type NotificationRequest struct {
	WebhookID *string `json:"webhookId"`
	UserID    *string `json:"userId"`
	Message   *string `json:"message"`
	Type      *string `json:"type"`
}

// SignatureChecker answers whether a payload was signed with a webhook's own secret.
type SignatureChecker interface {
	SignatureHolds(callContext context.Context, webhookID string, signature string, payload string) bool
}

// PersonChecker answers whether somebody is in the realm.
type PersonChecker interface {
	PersonExists(callContext context.Context, userID string) bool
}

func (feature *Feature) receiveNotification(responseWriter http.ResponseWriter, request *http.Request) {
	signature := request.Header.Get("X-Webhook-Signature")
	if signature == "" {
		_ = wire.WriteJSON(responseWriter, http.StatusUnauthorized,
			wire.NewAPIResponse(false, "Missing signature header"))
		return
	}

	raw, err := io.ReadAll(request.Body)
	if err != nil {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponse(false, "Invalid JSON payload"))
		return
	}

	var asked NotificationRequest
	if err := json.Unmarshal(raw, &asked); err != nil {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponse(false, "Invalid JSON payload"))
		return
	}

	if refusal := missingMember(asked); refusal != "" {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponse(false, refusal))
		return
	}

	kind := "INFO"
	if asked.Type != nil && *asked.Type != "" {
		kind = *asked.Type
	}

	if !feature.signatures.SignatureHolds(request.Context(), *asked.WebhookID, signature, string(raw)) {
		_ = wire.WriteJSON(responseWriter, http.StatusUnauthorized,
			wire.NewAPIResponse(false, "Invalid signature"))
		return
	}

	if !feature.people.PersonExists(request.Context(), *asked.UserID) {
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false,
			"An error occurred while processing the webhook notification"))
		return
	}

	if feature.callbacksOnlyLogged {
		feature.logger.Info("a provisioner asked for a notification, which observe mode does not write",
			slog.String("webhook.id", *asked.WebhookID), slog.String("user.id", *asked.UserID),
			slog.String("notification.type", knownKindOr(kind, "INFO")),
			slog.String("notification.message", *asked.Message))
		_ = wire.WriteJSON(responseWriter, http.StatusAccepted, wire.NewAPIResponse(true,
			"Written to the service log; this deployment does not write notifications from provisioners"))
		return
	}

	var written Response
	err = feature.changes.Within(request.Context(), func(workspace Changing) error {
		added, err := workspace.Notifications.Add(request.Context(), *asked.UserID, *asked.Message,
			knownKindOr(kind, "INFO"))
		if err != nil {
			return err
		}

		written = describe(added)
		return nil
	})
	if err != nil {
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false,
			"An error occurred while processing the webhook notification"))
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, written)
}

// missingMember names the first member the Java service insists on and did not get. The
// kind is not among them: an absent one becomes INFO rather than a refusal.
func missingMember(asked NotificationRequest) string {
	switch {
	case asked.WebhookID == nil || blank(*asked.WebhookID):
		return "Webhook ID is required"
	case asked.UserID == nil || blank(*asked.UserID):
		return "User ID is required"
	case asked.Message == nil || blank(*asked.Message):
		return "Message is required"
	default:
		return ""
	}
}

func blank(value string) bool {
	return strings.TrimSpace(value) == ""
}
