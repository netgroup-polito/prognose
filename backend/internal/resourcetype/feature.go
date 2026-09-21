package resourcetype

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// SiteDirectory answers who may see which site, and what a site is called.
type SiteDirectory interface {
	SiteName(callContext context.Context, siteID string) string
	UserSiteIDs(callContext context.Context, userID string) []string
	IsUserInSite(callContext context.Context, userID string, siteID string) bool
	IsUserSiteAdministrator(callContext context.Context, userID string, siteID string) bool
	HasGlobalAdministratorRole(callContext context.Context, userID string) bool
}

// Reader reads resource types from storage. The feature declares what it needs, so that
// a test can supply a simple stand-in and the real store stays free of test concerns.
type Reader interface {
	ListAll(queryContext context.Context) ([]ResourceType, error)
	ListBySite(queryContext context.Context, siteID string) ([]ResourceType, error)
	ListBySites(queryContext context.Context, siteIDs []string) ([]ResourceType, error)
	FindByIdentifier(queryContext context.Context, identifier int64) (ResourceType, error)
}

// Response is one resource type as the API returns it. The members appear in the order
// the Java DTO declares them, and the ones that are absent are left out.
type Response struct {
	Identifier       int64   `json:"id"`
	Name             *string `json:"name,omitempty"`
	Colour           *string `json:"color,omitempty"`
	SiteID           *string `json:"siteId,omitempty"`
	SiteName         *string `json:"siteName,omitempty"`
	CustomParameters *string `json:"customParameters,omitempty"`
}

// Feature serves the resource type endpoints.
type Feature struct {
	store     Reader
	changes   Transactor
	directory SiteDirectory
	logger    *slog.Logger
}

// NewFeature builds the feature from what it reads and what it changes.
func NewFeature(store Reader, changes Transactor, directory SiteDirectory, logger *slog.Logger) *Feature {
	return &Feature{store: store, changes: changes, directory: directory, logger: logger}
}

// Register mounts the resource type routes.
func (feature *Feature) Register(router web.Router) {
	router.Get("/resource-types", feature.listResourceTypes)
	router.Get("/resource-types/{id}", feature.showResourceType)
	router.Post("/resource-types", feature.createResourceType)
	router.Put("/resource-types/{id}", feature.updateResourceType)
	router.Delete("/resource-types/{id}", feature.deleteResourceType)
}

func (feature *Feature) listResourceTypes(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())
	requestedSite := request.URL.Query().Get("siteId")

	resourceTypes, err := feature.visibleResourceTypes(request.Context(), caller.Subject, requestedSite)
	if err != nil {
		feature.writeFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK,
		feature.describeAll(request.Context(), resourceTypes))
}

func (feature *Feature) showResourceType(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	resourceType, err := feature.store.FindByIdentifier(request.Context(), identifier)
	if err != nil {
		feature.writeFailure(responseWriter, err)
		return
	}

	if !feature.maySeeSite(request.Context(), caller.Subject, valueOrEmpty(resourceType.SiteID)) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK,
		feature.describe(request.Context(), resourceType))
}

// visibleResourceTypes reproduces ResourceTypeService.getAllResourceTypes, including the
// defect in its global administrator branch: that branch reads every resource type and
// then discards the result, so a global administrator receives only the types of the
// sites they belong to, exactly like anybody else. The behaviour is kept deliberately;
// changing it is a separate decision, made after this service is proven identical.
func (feature *Feature) visibleResourceTypes(requestContext context.Context, userID string, requestedSite string) ([]ResourceType, error) {
	if requestedSite != "" {
		if !feature.maySeeSite(requestContext, userID, requestedSite) {
			return nil, errAccessDenied
		}
		return feature.store.ListBySite(requestContext, requestedSite)
	}

	if feature.directory.HasGlobalAdministratorRole(requestContext, userID) {
		if _, err := feature.store.ListAll(requestContext); err != nil {
			return nil, err
		}
	}

	return feature.store.ListBySites(requestContext, feature.directory.UserSiteIDs(requestContext, userID))
}

func (feature *Feature) maySeeSite(requestContext context.Context, userID string, siteID string) bool {
	return feature.directory.IsUserInSite(requestContext, userID, siteID) ||
		feature.directory.HasGlobalAdministratorRole(requestContext, userID)
}

func (feature *Feature) describeAll(requestContext context.Context, resourceTypes []ResourceType) []Response {
	responses := make([]Response, 0, len(resourceTypes))
	for _, resourceType := range resourceTypes {
		responses = append(responses, feature.describe(requestContext, resourceType))
	}
	return responses
}

func (feature *Feature) describe(requestContext context.Context, resourceType ResourceType) Response {
	response := Response{
		Identifier:       resourceType.Identifier,
		Name:             resourceType.Name,
		Colour:           resourceType.Colour,
		SiteID:           resourceType.SiteID,
		CustomParameters: resourceType.CustomParameters,
	}

	if resourceType.SiteID != nil {
		if siteName := feature.directory.SiteName(requestContext, *resourceType.SiteID); siteName != "" {
			response.SiteName = &siteName
		}
	}

	return response
}

// writeFailure answers the way the Java controller does, which is with a status and no
// body at all: the resource type endpoints build their error responses with
// ResponseEntity.status(...).build().
func (feature *Feature) writeFailure(responseWriter http.ResponseWriter, failure error) {
	switch {
	case errors.Is(failure, ErrNotFound):
		wire.WriteStatusOnly(responseWriter, http.StatusNotFound)
	case errors.Is(failure, errAccessDenied):
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
	default:
		feature.logger.Error("serving resource types failed",
			slog.String("error.message", failure.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
	}
}

var errAccessDenied = errors.New("the caller may not see resource types in this site")

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
