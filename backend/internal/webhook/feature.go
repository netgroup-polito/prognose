// Package webhook serves the endpoints under /webhooks: the configurations that say where
// the service sends notifications, and the record of what it sent.
package webhook

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// PeopleDirectory answers which sites somebody administers, and what a site is called.
type PeopleDirectory interface {
	SiteName(callContext context.Context, siteID string) string
	AdministeredSiteIDs(callContext context.Context, userID string) []string
	AdministeredSiteNames(callContext context.Context, userID string) []string
	IsUserSiteAdministrator(callContext context.Context, userID string, siteID string) bool
	HasGlobalAdministratorRole(callContext context.Context, userID string) bool
}

// Reader reads webhook configurations and their logs from storage.
type Reader interface {
	ListAll(queryContext context.Context) ([]Configuration, error)
	ListBySites(queryContext context.Context, siteIDs []string) ([]Configuration, error)
	FindByIdentifier(queryContext context.Context, identifier int64) (Configuration, error)
	LogsOfWebhook(queryContext context.Context, webhookID int64, success *bool, page int, size int) ([]Log, int64, error)
	AccessibleLogs(queryContext context.Context, webhookIDs []int64, everything bool, success *bool,
		query string, page int, size int) ([]Log, int64, error)
}

// Response is one configuration as the API returns it, in the order the Java DTO declares
// its members. The signing secret is not among them: the mapper leaves it out, and it is
// only ever returned once, by the endpoint that creates a webhook.
type Response struct {
	Identifier          int64   `json:"id"`
	Name                *string `json:"name,omitempty"`
	URL                 *string `json:"url,omitempty"`
	EventType           *string `json:"eventType,omitempty"`
	Enabled             bool    `json:"enabled"`
	ResourceID          *int64  `json:"resourceId,omitempty"`
	ResourceName        *string `json:"resourceName,omitempty"`
	SiteID              *string `json:"siteId,omitempty"`
	SiteName            *string `json:"siteName,omitempty"`
	ResourceTypeID      *int64  `json:"resourceTypeId,omitempty"`
	ResourceTypeName    *string `json:"resourceTypeName,omitempty"`
	IncludeSubResources bool    `json:"includeSubResources"`
	MaximumRetries      int     `json:"maxRetries"`
	RetryDelaySeconds   int     `json:"retryDelaySeconds"`

	// Set only for provisioners from PROVISIONERS_FILE, so a stored webhook is answered
	// exactly as before. Those carry every event type, resource type and site they serve,
	// and cannot be changed through the API.
	ReadOnly          bool     `json:"readOnly,omitempty"`
	EventTypes        []string `json:"eventTypes,omitempty"`
	ResourceTypeNames []string `json:"resourceTypeNames,omitempty"`
	SiteIDs           []string `json:"siteIds,omitempty"`
}

// Feature serves the webhook endpoints.
type Feature struct {
	changes   Transactor
	receivers *http.Client
	store     Reader
	directory PeopleDirectory
	logger    *slog.Logger

	// Set when the provisioners come from a file. See UseStaticProvisioners.
	static *StaticProvisioners
}

// NewFeature builds the feature from what it reads.
func NewFeature(store Reader, changes Transactor, directory PeopleDirectory, logger *slog.Logger) *Feature {
	return &Feature{
		store:     store,
		changes:   changes,
		receivers: &http.Client{Timeout: deliveryTimeLimit},
		directory: directory,
		logger:    logger,
	}
}

// Register mounts the webhook routes.
func (feature *Feature) Register(router web.Router) {
	refuse := func(responseWriter http.ResponseWriter, _ *http.Request) {
		feature.refuseStaticChange(responseWriter)
	}

	router.Get("/webhooks", feature.either(feature.listConfigurations, feature.listStatic))
	router.Get("/webhooks/source", feature.showSource)
	router.Get("/webhooks/logs", feature.either(feature.listAccessibleLogs, feature.listStaticAccessibleLogs))
	router.Get("/webhooks/{id}", feature.either(feature.showConfiguration, feature.showStatic))
	router.Get("/webhooks/{id}/logs", feature.either(feature.listLogsOfWebhook, feature.listStaticLogsOfWebhook))
	router.Post("/webhooks", feature.either(feature.createConfiguration, refuse))
	router.Put("/webhooks/{id}", feature.either(feature.updateConfiguration, refuse))
	router.Delete("/webhooks/{id}", feature.either(feature.deleteConfiguration, refuse))
	router.Post("/webhooks/{id}/test", feature.either(feature.testConfiguration, feature.testStatic))
	router.Post("/webhooks/log", feature.either(feature.receiveLog, feature.receiveStaticLog))
}

// either serves a route from webhook_configs, or from PROVISIONERS_FILE when one is in use.
func (feature *Feature) either(stored http.HandlerFunc, fromFile http.HandlerFunc) http.HandlerFunc {
	return func(responseWriter http.ResponseWriter, request *http.Request) {
		if feature.static != nil {
			fromFile(responseWriter, request)
			return
		}
		stored(responseWriter, request)
	}
}

func (feature *Feature) listConfigurations(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	configurations, err := feature.accessibleConfigurations(request.Context(), caller.Subject)
	if err != nil {
		feature.logger.Error("listing webhooks failed", slog.String("error.message", err.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	responses := make([]Response, 0, len(configurations))
	for _, found := range configurations {
		responses = append(responses, feature.describe(request.Context(), found))
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, responses)
}

// showConfiguration answers with an empty 404 both when the configuration is absent and
// when the caller may not see it, because the Java controller turns an empty result from
// the service into notFound without distinguishing the two.
func (feature *Feature) showConfiguration(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	found, err := feature.store.FindByIdentifier(request.Context(), identifier)
	if err != nil {
		wire.WriteStatusOnly(responseWriter, http.StatusNotFound)
		return
	}

	if !feature.mayManage(request.Context(), caller.Subject, found) {
		wire.WriteStatusOnly(responseWriter, http.StatusNotFound)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, feature.describe(request.Context(), found))
}

func (feature *Feature) accessibleConfigurations(requestContext context.Context, userID string) ([]Configuration, error) {
	if feature.directory.HasGlobalAdministratorRole(requestContext, userID) {
		return feature.store.ListAll(requestContext)
	}

	administered := feature.directory.AdministeredSiteIDs(requestContext, userID)
	if len(administered) == 0 {
		return []Configuration{}, nil
	}

	return feature.store.ListBySites(requestContext, administered)
}

func (feature *Feature) mayManage(requestContext context.Context, userID string, found Configuration) bool {
	if feature.directory.HasGlobalAdministratorRole(requestContext, userID) {
		return true
	}
	if found.SiteID == nil {
		return false
	}

	return feature.directory.IsUserSiteAdministrator(requestContext, userID, *found.SiteID)
}

func (feature *Feature) describe(requestContext context.Context, found Configuration) Response {
	response := Response{
		Identifier:          found.Identifier,
		Name:                found.Name,
		URL:                 found.URL,
		EventType:           found.EventType,
		Enabled:             found.Enabled,
		ResourceID:          found.ResourceID,
		ResourceName:        found.ResourceName,
		ResourceTypeID:      found.ResourceTypeID,
		ResourceTypeName:    found.ResourceTypeName,
		IncludeSubResources: found.IncludeSubResources,
		MaximumRetries:      found.MaximumRetries,
		RetryDelaySeconds:   found.RetryDelaySeconds,
	}

	// The Java mapper fills in the site only when Keycloak knows the group, so a webhook
	// whose site has been removed reports neither its identifier nor its name.
	if found.SiteID != nil {
		if siteName := feature.directory.SiteName(requestContext, *found.SiteID); siteName != "" {
			response.SiteID = found.SiteID
			response.SiteName = &siteName
		}
	}

	return response
}

func (feature *Feature) listLogsOfWebhook(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())
	parameters := request.URL.Query()

	page, size, ok := feature.readPaging(responseWriter, parameters, 10)
	if !ok {
		return
	}
	success, ok := feature.readSuccess(responseWriter, parameters)
	if !ok {
		return
	}

	found, err := feature.store.FindByIdentifier(request.Context(), identifier)
	if err != nil || !feature.mayManage(request.Context(), caller.Subject, found) {
		_ = wire.WriteJSON(responseWriter, http.StatusForbidden, wire.NewAPIResponse(false,
			"You don't have permission to view logs for this webhook"))
		return
	}

	logs, total, err := feature.store.LogsOfWebhook(request.Context(), identifier, success, page, size)
	if err != nil {
		feature.writeLogFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, wire.NewAPIResponseWithData(true,
		"Webhook logs retrieved", NewPageResponse(logs, page, size, total)))
}

// listAccessibleLogs reproduces WebhookService.getAllAccessibleWebhookLogs, including the
// mistake in its site branch: it collects the names of the sites somebody administers and
// then looks for webhooks whose site identifier equals one of those names. A name never
// equals an identifier, so a site administrator always receives an empty page here.
func (feature *Feature) listAccessibleLogs(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())
	parameters := request.URL.Query()

	page, size, ok := feature.readPaging(responseWriter, parameters, 10)
	if !ok {
		return
	}
	success, ok := feature.readSuccess(responseWriter, parameters)
	if !ok {
		return
	}

	everything := feature.directory.HasGlobalAdministratorRole(request.Context(), caller.Subject)

	var webhookIDs []int64
	if !everything {
		configurations, err := feature.store.ListBySites(request.Context(),
			feature.directory.AdministeredSiteNames(request.Context(), caller.Subject))
		if err != nil {
			feature.writeLogFailure(responseWriter, err)
			return
		}
		for _, configuration := range configurations {
			if configuration.Enabled {
				webhookIDs = append(webhookIDs, configuration.Identifier)
			}
		}

		if len(webhookIDs) == 0 {
			_ = wire.WriteJSON(responseWriter, http.StatusOK, wire.NewAPIResponseWithData(true,
				"Webhook logs retrieved", describePagination(NewPageResponse(nil, page, size, 0))))
			return
		}
	}

	logs, total, err := feature.store.AccessibleLogs(request.Context(), webhookIDs, everything,
		success, parameters.Get("query"), page, size)
	if err != nil {
		feature.writeLogFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, wire.NewAPIResponseWithData(true,
		"Webhook logs retrieved", describePagination(NewPageResponse(logs, page, size, total))))
}

func describePagination(page PageResponse) LogsWithPagination {
	return LogsWithPagination{
		Logs:          page,
		TotalElements: page.TotalElements,
		TotalPages:    page.TotalPages,
		CurrentPage:   page.Number,
		HasNext:       !page.Last && page.TotalPages > 0,
		HasPrevious:   page.Number > 0,
	}
}

func (feature *Feature) readPaging(responseWriter http.ResponseWriter, parameters map[string][]string,
	defaultSize int) (int, int, bool) {

	page, ok := wholeNumber(responseWriter, firstValue(parameters, "page"), 0)
	if !ok {
		return 0, 0, false
	}

	size, ok := wholeNumber(responseWriter, firstValue(parameters, "size"), defaultSize)
	if !ok {
		return 0, 0, false
	}

	return page, size, true
}

func (feature *Feature) readSuccess(responseWriter http.ResponseWriter, parameters map[string][]string) (*bool, bool) {
	switch firstValue(parameters, "success") {
	case "":
		return nil, true
	case "true":
		wanted := true
		return &wanted, true
	case "false":
		wanted := false
		return &wanted, true
	default:
		web.WriteBooleanConversionFailure(responseWriter, firstValue(parameters, "success"), "success")
		return nil, false
	}
}

func (feature *Feature) writeLogFailure(responseWriter http.ResponseWriter, failure error) {
	feature.logger.Error("serving webhook logs failed", slog.String("error.message", failure.Error()))
	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false,
		"An error occurred while retrieving webhook logs: "+failure.Error()))
}

func wholeNumber(responseWriter http.ResponseWriter, rawValue string, fallback int) (int, bool) {
	if rawValue == "" {
		return fallback, true
	}

	number, err := strconv.Atoi(rawValue)
	if err != nil {
		web.WriteIntegerConversionFailure(responseWriter, rawValue)
		return 0, false
	}

	return number, true
}

func firstValue(parameters map[string][]string, name string) string {
	if values, present := parameters[name]; present && len(values) > 0 {
		return values[0]
	}
	return ""
}
