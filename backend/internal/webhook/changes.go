package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/javatext"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

const (
	webhookNameLimit = 100
	webhookURLLimit  = 255

	unknownSiteName = "Unknown site"
)

// The Java methods Spring names when a request arrives without a body at all.
const (
	createWebhookSignature = "public org.springframework.http.ResponseEntity<java.lang.Object> " +
		"it.polito.cloudresources.be.controller.WebhookController.createWebhook(" +
		"it.polito.cloudresources.be.dto.webhooks.WebhookConfigDTO,org.springframework.security.core.Authentication)"

	updateWebhookSignature = "public org.springframework.http.ResponseEntity<java.lang.Object> " +
		"it.polito.cloudresources.be.controller.WebhookController.updateWebhook(" +
		"java.lang.Long,it.polito.cloudresources.be.dto.webhooks.WebhookConfigDTO,org.springframework.security.core.Authentication)"
)

// KnownEventTypes are the events a webhook may ask for, in the order the Java enum
// declares them.
var KnownEventTypes = []string{
	"ALL", "EVENT_CREATED", "EVENT_UPDATED", "EVENT_DELETED", "EVENT_START", "EVENT_END",
	"RESOURCE_CREATED", "RESOURCE_UPDATED", "RESOURCE_DELETED", "RESOURCE_STATUS_CHANGED",
}

// Request is a webhook configuration as a caller sends it. The flags and the counts are
// plain values in Java, with the defaults the DTO declares.
type Request struct {
	Name                *string `json:"name"`
	URL                 *string `json:"url"`
	EventType           *string `json:"eventType"`
	Enabled             *bool   `json:"enabled"`
	ResourceID          *int64  `json:"resourceId"`
	SiteID              *string `json:"siteId"`
	ResourceTypeID      *int64  `json:"resourceTypeId"`
	IncludeSubResources *bool   `json:"includeSubResources"`
	MaximumRetries      *int    `json:"maxRetries"`
	RetryDelaySeconds   *int    `json:"retryDelaySeconds"`
}

// Validate returns the messages the Java bean validation produces for a configuration.
func (wanted Request) Validate() wire.ValidationFailures {
	failures := wire.ValidationFailures{}

	switch {
	case wire.IsBlank(wanted.Name):
		failures["name"] = "Name is required"
	case wire.TooLong(wanted.Name, webhookNameLimit):
		failures["name"] = "Name cannot exceed 100 characters"
	}

	switch {
	case wire.IsBlank(wanted.URL):
		failures["url"] = "URL is required"
	case wire.TooLong(wanted.URL, webhookURLLimit):
		failures["url"] = "URL cannot exceed 255 characters"
	}

	if wire.IsBlank(wanted.SiteID) {
		failures["siteId"] = "Site ID is required"
	}

	return failures
}

// asConfiguration fills in the defaults the Java DTO declares for the members a payload
// leaves out: every event, switched on, without sub-resources, three retries a minute apart.
func (wanted Request) asConfiguration() Configuration {
	configuration := Configuration{
		Name:              wanted.Name,
		URL:               wanted.URL,
		EventType:         wanted.EventType,
		Enabled:           true,
		ResourceID:        wanted.ResourceID,
		ResourceTypeID:    wanted.ResourceTypeID,
		SiteID:            wanted.SiteID,
		MaximumRetries:    3,
		RetryDelaySeconds: 60,
	}

	if configuration.EventType == nil {
		everything := "ALL"
		configuration.EventType = &everything
	}
	if wanted.Enabled != nil {
		configuration.Enabled = *wanted.Enabled
	}
	if wanted.IncludeSubResources != nil {
		configuration.IncludeSubResources = *wanted.IncludeSubResources
	}
	if wanted.MaximumRetries != nil {
		configuration.MaximumRetries = *wanted.MaximumRetries
	}
	if wanted.RetryDelaySeconds != nil {
		configuration.RetryDelaySeconds = *wanted.RetryDelaySeconds
	}

	return configuration
}

// CreatedResponse is what the create endpoint answers with: the configuration, and the
// signing secret, which is shown this once and never again by that endpoint.
type CreatedResponse struct {
	Webhook      Response `json:"webhook"`
	ClientSecret string   `json:"clientSecret"`
}

// createConfiguration writes a new webhook. Nobody is checked unless the payload names a
// resource: the Java service only asks about permission when there is a resource to ask
// about, so a webhook for a site alone may be created by anybody with a token.
func (feature *Feature) createConfiguration(responseWriter http.ResponseWriter, request *http.Request) {
	wanted, readable := readRequest(responseWriter, request, createWebhookSignature)
	if !readable {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	var created CreatedResponse
	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		if err := feature.checkTargetsBelongToSite(request.Context(), workspace, wanted, caller.Subject); err != nil {
			return err
		}

		secret, err := newSigningSecret()
		if err != nil {
			return err
		}

		added, err := workspace.Webhooks.Add(request.Context(), wanted.asConfiguration(), secret)
		if err != nil {
			return err
		}

		if err := feature.record(request.Context(), workspace, auditlog.ActionCreate, added,
			"User "+caller.Subject+" created webhook "+valueOrEmpty(added.Name)); err != nil {
			return err
		}

		stored, err := workspace.Webhooks.FindByIdentifier(request.Context(), added.Identifier)
		if err != nil {
			return err
		}

		created = CreatedResponse{
			Webhook:      feature.describe(request.Context(), stored),
			ClientSecret: secret,
		}
		return nil
	})
	if err != nil {
		feature.writeChangeFailure(responseWriter, err, "creating")
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusCreated, created)
}

func (feature *Feature) updateConfiguration(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	wanted, readable := readRequest(responseWriter, request, updateWebhookSignature)
	if !readable {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	var updated Response
	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		existing, err := workspace.Webhooks.FindByIdentifier(request.Context(), identifier)
		if err != nil {
			return errWebhookNotFound{identifier: identifier}
		}

		if !feature.mayManage(request.Context(), caller.Subject, existing) {
			return errDenied{reason: "You don't have permission to update this webhook"}
		}

		// The site, the resource and the resource type cannot be moved: naming a different
		// one is refused rather than applied, and naming the same one is accepted.
		if err := refuseMove(wanted, existing); err != nil {
			return err
		}

		changed := existing
		changed.Name = wanted.Name
		changed.URL = wanted.URL
		changed.EventType = wanted.EventType
		changed.Enabled = wanted.Enabled != nil && *wanted.Enabled
		changed.MaximumRetries = 3
		changed.RetryDelaySeconds = 60

		if wanted.MaximumRetries != nil {
			changed.MaximumRetries = *wanted.MaximumRetries
		}
		if wanted.RetryDelaySeconds != nil {
			changed.RetryDelaySeconds = *wanted.RetryDelaySeconds
		}

		if err := workspace.Webhooks.Replace(request.Context(), changed); err != nil {
			return err
		}

		if err := feature.record(request.Context(), workspace, auditlog.ActionUpdate, changed,
			"User "+caller.Subject+" updated webhook "+valueOrEmpty(changed.Name)); err != nil {
			return err
		}

		stored, err := workspace.Webhooks.FindByIdentifier(request.Context(), identifier)
		if err != nil {
			return err
		}

		updated = feature.describe(request.Context(), stored)
		return nil
	})
	if err != nil {
		feature.writeChangeFailure(responseWriter, err, "updating")
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, updated)
}

func (feature *Feature) deleteConfiguration(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		existing, err := workspace.Webhooks.FindByIdentifier(request.Context(), identifier)
		if err != nil {
			return ErrNotFound
		}

		if !feature.mayManage(request.Context(), caller.Subject, existing) {
			return errDenied{reason: "You don't have permission to delete this webhook"}
		}

		if err := workspace.Webhooks.Remove(request.Context(), identifier); err != nil {
			return err
		}

		return feature.record(request.Context(), workspace, auditlog.ActionDelete, existing,
			"User "+caller.Subject+" deleted webhook "+valueOrEmpty(existing.Name))
	})

	switch {
	case errors.Is(err, ErrNotFound):
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, "Webhook not found"))
	case err != nil:
		feature.writeChangeFailure(responseWriter, err, "deleting")
	default:
		_ = wire.WriteJSON(responseWriter, http.StatusOK,
			wire.NewAPIResponse(true, "Webhook deleted successfully"))
	}
}

// testConfiguration sends one delivery to the receiver and records it, whether or not the
// webhook is switched on. A receiver that refuses, or cannot be reached at all, makes the
// answer a 500 saying only that the test failed.
func (feature *Feature) testConfiguration(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		existing, err := workspace.Webhooks.FindByIdentifier(request.Context(), identifier)
		if err != nil {
			return errWebhookNotFound{identifier: identifier}
		}

		if !feature.mayManage(request.Context(), caller.Subject, existing) {
			return errDenied{reason: "You don't have permission to test this webhook"}
		}

		secret, err := workspace.Webhooks.FindSecret(request.Context(), identifier)
		if err != nil {
			return err
		}

		return feature.deliverTest(request.Context(), workspace, existing, secret)
	})

	switch {
	case err == nil:
		_ = wire.WriteJSON(responseWriter, http.StatusOK,
			wire.NewAPIResponse(true, "Test webhook sent successfully"))
	case errors.Is(err, errDeliveryFailed):
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError,
			wire.NewAPIResponse(false, "Failed to send test webhook"))
	default:
		feature.writeChangeFailure(responseWriter, err, "testing")
	}
}

// refuseMove refuses a change that would move a webhook to another site, resource or
// resource type. Naming the one it already has is fine; naming a different one is not.
func refuseMove(wanted Request, existing Configuration) error {
	if wanted.SiteID != nil && valueOrEmpty(wanted.SiteID) != valueOrEmpty(existing.SiteID) {
		return errRefused{reason: "Cannot update siteId. Please create a new webhook instead."}
	}
	if wanted.ResourceID != nil && !sameNumber(wanted.ResourceID, existing.ResourceID) {
		return errRefused{reason: "Cannot update resourceId. Please create a new webhook instead."}
	}
	if wanted.ResourceTypeID != nil && !sameNumber(wanted.ResourceTypeID, existing.ResourceTypeID) {
		return errRefused{reason: "Cannot update resourceTypeId. Please create a new webhook instead."}
	}

	return nil
}

func sameNumber(wanted *int64, existing *int64) bool {
	return existing != nil && wanted != nil && *wanted == *existing
}

// checkTargetsBelongToSite refuses a configuration whose resource or resource type is in a
// different site from the one it names, and one whose resource the caller may not manage.
func (feature *Feature) checkTargetsBelongToSite(requestContext context.Context, workspace Changing,
	wanted Request, callerID string) error {

	if wanted.ResourceID != nil {
		siteOfResource, err := workspace.Webhooks.ResourceSiteOf(requestContext, *wanted.ResourceID)
		if err != nil {
			return errResourceNotFound{identifier: *wanted.ResourceID}
		}

		if siteOfResource != valueOrEmpty(wanted.SiteID) {
			return errRefused{reason: "The selected resource does not belong to the specified site"}
		}

		if !feature.directory.HasGlobalAdministratorRole(requestContext, callerID) &&
			!feature.directory.IsUserSiteAdministrator(requestContext, callerID, siteOfResource) {
			return errDenied{reason: "You don't have permission to create webhooks for this resource"}
		}
	}

	if wanted.ResourceTypeID != nil {
		siteOfType, err := workspace.Webhooks.ResourceTypeSiteOf(requestContext, *wanted.ResourceTypeID)
		if err != nil || siteOfType != valueOrEmpty(wanted.SiteID) {
			return errRefused{reason: "The selected resource type does not belong to the specified site"}
		}
	}

	return nil
}

func (feature *Feature) record(requestContext context.Context, workspace Changing,
	action auditlog.Action, configuration Configuration, details string) error {

	siteName := feature.directory.SiteName(requestContext, valueOrEmpty(configuration.SiteID))
	if siteName == "" {
		siteName = unknownSiteName
	}

	return workspace.Audit.Record(requestContext, auditlog.RecordedAction{
		Kind:       auditlog.KindAdministrator,
		Action:     action,
		EntityType: "WEBHOOK",
		EntityID:   javatext.Identifier(configuration.Identifier),
		Details:    details,
		SiteName:   siteName,
	})
}

// newSigningSecret makes the key the receiver checks a delivery's signature with: thirty
// two random bytes in base64, as the Java service generates it.
func newSigningSecret() (string, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}

	return base64.StdEncoding.EncodeToString(key), nil
}

// SignPayload returns the signature a delivery carries in X-Webhook-Signature: the
// HMAC-SHA256 of the body under the webhook's secret, in base64.
func SignPayload(payload string, secret string) string {
	signer := hmac.New(sha256.New, []byte(secret))
	_, _ = signer.Write([]byte(payload))

	return base64.StdEncoding.EncodeToString(signer.Sum(nil))
}

// SignatureMatches reports whether a signature is the one SignPayload gives for this payload
// and secret. The comparison takes the same time wherever the two first differ, so a caller
// cannot find a valid signature a byte at a time by timing the refusals.
func SignatureMatches(payload string, secret string, signature string) bool {
	return hmac.Equal([]byte(SignPayload(payload, secret)), []byte(signature))
}

func readRequest(responseWriter http.ResponseWriter, request *http.Request,
	javaSignature string) (Request, bool) {

	var wanted Request

	if err := web.ReadJSONBody(request, &wanted, javaSignature); err != nil {
		web.WriteUnreadableBodyFailure(responseWriter, err)
		return Request{}, false
	}

	if failures := wanted.Validate(); len(failures) > 0 {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponseWithData(false, "Validation failed", failures))
		return Request{}, false
	}

	if wanted.EventType != nil && !isKnownEventType(*wanted.EventType) {
		web.WriteEnumConversionFailure(responseWriter, *wanted.EventType,
			"it.polito.cloudresources.be.model.WebhookEventType")
		return Request{}, false
	}

	return wanted, true
}

func isKnownEventType(eventType string) bool {
	for _, known := range KnownEventTypes {
		if known == eventType {
			return true
		}
	}
	return false
}

func (feature *Feature) writeChangeFailure(responseWriter http.ResponseWriter, failure error, doing string) {
	var denied errDenied
	var refused errRefused
	var missingWebhook errWebhookNotFound
	var missingResource errResourceNotFound

	switch {
	case errors.As(failure, &denied):
		_ = wire.WriteJSON(responseWriter, http.StatusForbidden,
			wire.NewAPIResponse(false, denied.reason))
	case errors.As(failure, &refused):
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponse(false, refused.reason))
	case errors.As(failure, &missingWebhook):
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, missingWebhook.Error()))
	case errors.As(failure, &missingResource):
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, missingResource.Error()))
	default:
		feature.logger.Error("changing a webhook failed", slog.String("error.message", failure.Error()))
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false,
			"An error occurred while "+doing+" the webhook: "+failure.Error()))
	}
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

var errDeliveryFailed = errors.New("the receiver did not accept the delivery")

type errDenied struct {
	reason string
}

func (failure errDenied) Error() string { return failure.reason }

type errRefused struct {
	reason string
}

func (failure errRefused) Error() string { return failure.reason }

type errWebhookNotFound struct {
	identifier int64
}

func (failure errWebhookNotFound) Error() string {
	return "Webhook not found with ID: " + javatext.Identifier(failure.identifier)
}

type errResourceNotFound struct {
	identifier int64
}

func (failure errResourceNotFound) Error() string {
	return "Resource not found with ID: " + javatext.Identifier(failure.identifier)
}

// deliveryTimeLimit is how long a delivery may take before it counts as failed.
const deliveryTimeLimit = 30 * time.Second
