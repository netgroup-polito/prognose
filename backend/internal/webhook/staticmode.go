package webhook

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/javatext"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// What the API answers when asked to change a webhook while the provisioners come from a file.
const staticRefusal = "Webhooks are set by this deployment's PROVISIONERS_FILE and cannot be " +
	"created, changed or deleted through the API"

// SourceResponse says where the webhooks this service sends to are defined.
type SourceResponse struct {
	Source string `json:"source"`
}

const (
	sourceDatabase = "database"
	sourceFile     = "file"
)

// UseStaticProvisioners makes the endpoints serve the provisioners listed in PROVISIONERS_FILE
// instead of webhook_configs, which is then neither read nor written.
//
// No delivery or callback is written to webhook_logs either. Its rows point at
// webhook_configs, and a provisioner's identifier from the file may be the identifier of a
// stored webhook belonging to someone else, so a row written for one would appear in the
// other's history. Deliveries are written to the service's log instead.
func (feature *Feature) UseStaticProvisioners(static *StaticProvisioners) {
	feature.static = static
}

func (feature *Feature) showSource(responseWriter http.ResponseWriter, _ *http.Request) {
	source := sourceDatabase
	if feature.static != nil {
		source = sourceFile
	}
	_ = wire.WriteJSON(responseWriter, http.StatusOK, SourceResponse{Source: source})
}

func (feature *Feature) refuseStaticChange(responseWriter http.ResponseWriter) {
	_ = wire.WriteJSON(responseWriter, http.StatusConflict, wire.NewAPIResponse(false, staticRefusal))
}

// visibleStatic returns the provisioners somebody may see. A global administrator sees every
// one; a site administrator sees those that serve one of their sites, including those that
// serve every site; anyone else sees none, as with stored webhooks.
func (feature *Feature) visibleStatic(requestContext context.Context, userID string) []StaticProvisioner {
	all := feature.static.All()
	if feature.directory.HasGlobalAdministratorRole(requestContext, userID) {
		return all
	}

	administered := feature.directory.AdministeredSiteIDs(requestContext, userID)
	if len(administered) == 0 {
		return []StaticProvisioner{}
	}

	visible := []StaticProvisioner{}
	for _, provisioner := range all {
		if provisioner.Sees(administered) {
			visible = append(visible, provisioner)
		}
	}
	return visible
}

func (feature *Feature) findVisibleStatic(requestContext context.Context, userID string,
	identifier int64) (StaticProvisioner, bool) {

	for _, provisioner := range feature.visibleStatic(requestContext, userID) {
		if provisioner.Identifier == identifier {
			return provisioner, true
		}
	}
	return StaticProvisioner{}, false
}

func describeStatic(provisioner StaticProvisioner) Response {
	name := provisioner.Name
	address := provisioner.URL

	eventTypes := provisioner.EventTypes
	if len(eventTypes) == 0 {
		eventTypes = []string{"ALL"}
	}

	return Response{
		Identifier:        provisioner.Identifier,
		Name:              &name,
		URL:               &address,
		Enabled:           true,
		ReadOnly:          true,
		EventTypes:        eventTypes,
		ResourceTypeNames: provisioner.ResourceTypes,
		SiteIDs:           provisioner.Sites,
	}
}

func (feature *Feature) listStatic(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	responses := []Response{}
	for _, provisioner := range feature.visibleStatic(request.Context(), caller.Subject) {
		responses = append(responses, describeStatic(provisioner))
	}
	_ = wire.WriteJSON(responseWriter, http.StatusOK, responses)
}

func (feature *Feature) showStatic(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())
	provisioner, found := feature.findVisibleStatic(request.Context(), caller.Subject, identifier)
	if !found {
		wire.WriteStatusOnly(responseWriter, http.StatusNotFound)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, describeStatic(provisioner))
}

// testStatic sends the same test delivery a stored webhook gets, signed with the
// provisioner's secret, and answers the same way. The attempt goes to the service's log.
func (feature *Feature) testStatic(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())
	provisioner, found := feature.findVisibleStatic(request.Context(), caller.Subject, identifier)
	if !found {
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound, wire.NewAPIResponse(false,
			errWebhookNotFound{identifier: identifier}.Error()))
		return
	}

	now := time.Now()
	body, err := wire.Marshal(testPayload{
		EventType: "ALL",
		Timestamp: wire.NewEntityMoment(now),
		WebhookID: javatext.Identifier(provisioner.Identifier),
		Data: testPayloadData{
			Message:   "This is a test event",
			Timestamp: wire.NewEntityMoment(now),
			WebhookID: provisioner.Identifier,
		},
	})
	if err != nil {
		feature.writeChangeFailure(responseWriter, err, "testing")
		return
	}

	statusCode, answered, reachErr := feature.send(request.Context(), provisioner.URL,
		string(body), provisioner.Secret())

	switch {
	case reachErr != nil:
		feature.logger.Warn("a test delivery to a provisioner never arrived",
			slog.Int64("webhook.id", provisioner.Identifier), slog.String("webhook.name", provisioner.Name),
			slog.String("error.message", reachErr.Error()))
	case statusCode < 200 || statusCode >= 300:
		feature.logger.Warn("a provisioner refused a test delivery",
			slog.Int64("webhook.id", provisioner.Identifier), slog.String("webhook.name", provisioner.Name),
			slog.Int("http.response.status_code", statusCode), slog.String("response.body", answered))
	default:
		feature.logger.Info("a provisioner accepted a test delivery",
			slog.Int64("webhook.id", provisioner.Identifier), slog.String("webhook.name", provisioner.Name),
			slog.Int("http.response.status_code", statusCode))
		_ = wire.WriteJSON(responseWriter, http.StatusOK,
			wire.NewAPIResponse(true, "Test webhook sent successfully"))
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError,
		wire.NewAPIResponse(false, "Failed to send test webhook"))
}

// The logs of provisioners from the file are in the service's log, so both log endpoints
// answer with an empty page rather than with the stored history of other webhooks.
func (feature *Feature) listStaticLogsOfWebhook(responseWriter http.ResponseWriter, request *http.Request) {
	page, size, ok := feature.readPaging(responseWriter, request.URL.Query(), 10)
	if !ok {
		return
	}
	_ = wire.WriteJSON(responseWriter, http.StatusOK, wire.NewAPIResponseWithData(true,
		"Webhook logs retrieved", NewPageResponse(nil, page, size, 0)))
}

func (feature *Feature) listStaticAccessibleLogs(responseWriter http.ResponseWriter, request *http.Request) {
	page, size, ok := feature.readPaging(responseWriter, request.URL.Query(), 10)
	if !ok {
		return
	}
	_ = wire.WriteJSON(responseWriter, http.StatusOK, wire.NewAPIResponseWithData(true,
		"Webhook logs retrieved", describePagination(NewPageResponse(nil, page, size, 0))))
}

// receiveStaticLog checks a provisioner's report of a delivery against its secret and writes
// it to the service's log. It is answered 202 rather than 201, because nothing was created.
func (feature *Feature) receiveStaticLog(responseWriter http.ResponseWriter, request *http.Request) {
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
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest, wire.NewAPIResponse(false, refusal))
		return
	}

	if !feature.static.SignatureHolds(request.Context(), *reported.WebhookID, signature, string(raw)) {
		_ = wire.WriteJSON(responseWriter, http.StatusUnauthorized,
			wire.NewAPIResponse(false, "Invalid signature"))
		return
	}

	attributes := []any{
		slog.String("webhook.id", *reported.WebhookID),
		slog.String("event.type", *reported.EventType),
		slog.Bool("webhook.success", *reported.Success),
	}
	if reported.StatusCode != nil {
		attributes = append(attributes, slog.Int("http.response.status_code", *reported.StatusCode))
	}
	if reported.ResourceID != nil {
		attributes = append(attributes, slog.Int64("resource.id", *reported.ResourceID))
	}
	if reported.Response != nil {
		attributes = append(attributes, slog.String("response.body", *reported.Response))
	}
	feature.logger.Info("a provisioner reported a delivery", attributes...)

	_ = wire.WriteJSON(responseWriter, http.StatusAccepted, wire.NewAPIResponse(true,
		"Written to the service log; deliveries to provisioners from PROVISIONERS_FILE are not stored"))
}
