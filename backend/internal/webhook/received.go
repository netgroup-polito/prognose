package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// LogRequest is a delivery a receiver reports back to the service. The webhook is named by
// a string, and the payload is the body that was sent.
type LogRequest struct {
	WebhookID  *string `json:"webhookId"`
	EventType  *string `json:"eventType"`
	Payload    *string `json:"payload"`
	StatusCode *int    `json:"statusCode"`
	Response   *string `json:"response"`
	Success    *bool   `json:"success"`
	RetryCount *int    `json:"retryCount"`
	ResourceID *int64  `json:"resourceId"`
}

// receiveLog records a delivery a receiver reports. The caller proves who they are with a
// signature over the exact bytes they sent, checked against the webhook's own secret; there
// is no token on this endpoint.
func (feature *Feature) receiveLog(responseWriter http.ResponseWriter, request *http.Request) {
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

	var reported LogRequest
	if err := json.Unmarshal(raw, &reported); err != nil {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponse(false, "Invalid JSON payload"))
		return
	}

	if refusal := missingMember(reported); refusal != "" {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponse(false, refusal))
		return
	}

	var recorded LogResponse
	err = feature.changes.Within(request.Context(), func(workspace Changing) error {
		if !feature.signatureHolds(request.Context(), workspace, *reported.WebhookID,
			signature, string(raw)) {
			return errBadSignature
		}

		identifier, err := strconv.ParseInt(*reported.WebhookID, 10, 64)
		if err != nil {
			return errUnreadableIdentifier
		}

		if _, err := workspace.Webhooks.FindByIdentifier(request.Context(), identifier); err != nil {
			return ErrNotFound
		}

		if reported.ResourceID != nil {
			if _, err := workspace.Webhooks.ResourceSiteOf(request.Context(), *reported.ResourceID); err != nil {
				return errNoSuchResource
			}
		}

		retryCount := 0
		if reported.RetryCount != nil {
			retryCount = *reported.RetryCount
		}

		stored, err := workspace.Webhooks.AddReportedDelivery(request.Context(), Delivery{
			WebhookID:  identifier,
			ResourceID: reported.ResourceID,
			EventType:  *reported.EventType,
			Payload:    *reported.Payload,
			StatusCode: reported.StatusCode,
			Response:   textOrEmpty(reported.Response),
			Succeeded:  *reported.Success,
		}, retryCount)
		if err != nil {
			return err
		}

		recorded = stored
		return nil
	})

	switch {
	case errors.Is(err, errBadSignature):
		_ = wire.WriteJSON(responseWriter, http.StatusUnauthorized,
			wire.NewAPIResponse(false, "Invalid signature"))
	case errors.Is(err, errUnreadableIdentifier):
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponse(false, "Invalid webhook ID format"))
	case errors.Is(err, ErrNotFound):
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, "Webhook not found"))
	case errors.Is(err, errNoSuchResource):
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, "Resource not found"))
	case err != nil:
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false,
			"An error occurred while processing the webhook log creation"))
	default:
		_ = wire.WriteJSON(responseWriter, http.StatusCreated, recorded)
	}
}

// signatureHolds checks a reported delivery against the webhook's secret. A webhook that
// is switched off never passes, whatever the signature says.
func (feature *Feature) signatureHolds(requestContext context.Context, workspace Changing,
	webhookID string, signature string, payload string) bool {

	identifier, err := strconv.ParseInt(webhookID, 10, 64)
	if err != nil {
		return false
	}

	configuration, err := workspace.Webhooks.FindByIdentifier(requestContext, identifier)
	if err != nil || !configuration.Enabled {
		return false
	}

	secret, err := workspace.Webhooks.FindSecret(requestContext, identifier)
	if err != nil || secret == "" {
		return false
	}

	return SignatureMatches(payload, secret, signature)
}

// missingMember names the first member the Java service insists on and did not get.
func missingMember(reported LogRequest) string {
	switch {
	case reported.WebhookID == nil || *reported.WebhookID == "":
		return "Webhook ID is required"
	case reported.EventType == nil:
		return "Event type is required"
	case reported.Payload == nil || *reported.Payload == "":
		return "Payload is required"
	case reported.Success == nil:
		return "Success status is required"
	default:
		return ""
	}
}

func textOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

var errBadSignature = errors.New("the signature does not match")

var errUnreadableIdentifier = errors.New("the webhook identifier is not a number")

var errNoSuchResource = errors.New("no resource has that identifier")
