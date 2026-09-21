package resource

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"

	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// SiteDirectory answers who belongs to which site, and what a site is called.
type SiteDirectory interface {
	SiteName(callContext context.Context, siteID string) string
	UserSiteIDs(callContext context.Context, userID string) []string
	IsUserInSite(callContext context.Context, userID string, siteID string) bool
	IsUserSiteAdministrator(callContext context.Context, userID string, siteID string) bool
	HasGlobalAdministratorRole(callContext context.Context, userID string) bool
}

// Reader reads resources from storage.
type Reader interface {
	ListAll(queryContext context.Context) ([]Resource, error)
	ListBySite(queryContext context.Context, siteID string) ([]Resource, error)
	ListBySites(queryContext context.Context, siteIDs []string) ([]Resource, error)
	ListBySitesAndStatus(queryContext context.Context, siteIDs []string, status string) ([]Resource, error)
	ListBySitesAndType(queryContext context.Context, siteIDs []string, typeID int64) ([]Resource, error)
	Search(queryContext context.Context, siteIDs []string, query string) ([]Resource, error)
	FindByIdentifier(queryContext context.Context, identifier int64) (Resource, error)
}

// Response is one resource as the API returns it, with the members in the order the Java
// DTO declares them.
type Response struct {
	Identifier     int64   `json:"id"`
	Name           *string `json:"name,omitempty"`
	ParentID       *int64  `json:"parentId,omitempty"`
	SubResourceIDs []int64 `json:"subResourceIds"`
	ParentName     *string `json:"parentName,omitempty"`
	Specifications *string `json:"specs,omitempty"`
	Location       *string `json:"location,omitempty"`
	Status         *string `json:"status,omitempty"`
	TypeID         *int64  `json:"typeId,omitempty"`
	SiteID         *string `json:"siteId,omitempty"`
	TypeName       *string `json:"typeName,omitempty"`
	TypeColour     *string `json:"typeColor,omitempty"`
	SiteName       *string `json:"siteName,omitempty"`
}

// KnownStatuses are the states a resource may be in, in the order the Java enum declares them.
var KnownStatuses = []string{"ACTIVE", "MAINTENANCE", "UNAVAILABLE"}

// Feature serves the resource endpoints.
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

// Register mounts the resource routes. The search route is mounted before the one with a
// placeholder so that /resources/search is not read as a resource named "search".
func (feature *Feature) Register(router web.Router) {
	router.Get("/resources", feature.listResources)
	router.Get("/resources/search", feature.searchResources)
	router.Get("/resources/{id}", feature.showResource)
	router.Post("/resources", feature.createResource)
	router.Put("/resources/{id}", feature.updateResource)
	router.Patch("/resources/{id}/status", feature.updateResourceStatus)
	router.Delete("/resources/{id}", feature.deleteResource)
}

func (feature *Feature) listResources(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()

	parameters := request.URL.Query()
	requestedSite := parameters.Get("siteId")
	requestedStatus := parameters.Get("status")
	requestedType := parameters.Get("typeId")

	if requestedStatus != "" && !slices.Contains(KnownStatuses, requestedStatus) {
		web.WriteEnumConversionFailure(responseWriter, requestedStatus,
			"it.polito.cloudresources.be.model.ResourceStatus")
		return
	}

	resources, err := feature.selectResources(requestContext, caller.Subject,
		requestedSite, requestedStatus, requestedType)
	if err != nil {
		feature.writeFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, feature.describeAll(requestContext, resources))
}

func (feature *Feature) searchResources(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	query, provided := request.URL.Query()["query"]
	if !provided || len(query) == 0 {
		web.WriteMissingParameterFailure(responseWriter, "query", "String")
		return
	}

	siteIDs := feature.directory.UserSiteIDs(request.Context(), caller.Subject)

	resources, err := feature.store.Search(request.Context(), siteIDs, query[0])
	if err != nil {
		feature.writeFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, feature.describeAll(request.Context(), resources))
}

func (feature *Feature) showResource(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	found, err := feature.store.FindByIdentifier(request.Context(), identifier)
	if err != nil {
		feature.writeFailure(responseWriter, err)
		return
	}

	// The Java service checks membership of the resource's site here without the usual
	// exception for a global administrator, so an administrator outside the site is
	// refused. That is reproduced, not corrected.
	siteIDs := feature.directory.UserSiteIDs(request.Context(), caller.Subject)
	if !slices.Contains(siteIDs, valueOrEmpty(found.SiteID)) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, feature.describe(request.Context(), found))
}

// selectResources follows the order the Java controller uses to choose a query: a site
// wins over a status, which wins over a type.
func (feature *Feature) selectResources(requestContext context.Context, userID string,
	requestedSite string, requestedStatus string, requestedType string) ([]Resource, error) {

	if requestedSite != "" {
		if !feature.directory.IsUserInSite(requestContext, userID, requestedSite) &&
			!feature.directory.HasGlobalAdministratorRole(requestContext, userID) {
			return nil, errAccessDenied
		}
		return feature.store.ListBySite(requestContext, requestedSite)
	}

	if requestedStatus != "" {
		return feature.store.ListBySitesAndStatus(requestContext,
			feature.directory.UserSiteIDs(requestContext, userID), requestedStatus)
	}

	if requestedType != "" {
		typeIdentifier, err := strconv.ParseInt(requestedType, 10, 64)
		if err != nil {
			return nil, numberExpected{value: requestedType}
		}
		return feature.store.ListBySitesAndType(requestContext,
			feature.directory.UserSiteIDs(requestContext, userID), typeIdentifier)
	}

	if feature.directory.HasGlobalAdministratorRole(requestContext, userID) {
		return feature.store.ListAll(requestContext)
	}

	return feature.store.ListBySites(requestContext, feature.directory.UserSiteIDs(requestContext, userID))
}

func (feature *Feature) describeAll(requestContext context.Context, resources []Resource) []Response {
	responses := make([]Response, 0, len(resources))
	for _, found := range resources {
		responses = append(responses, feature.describe(requestContext, found))
	}
	return responses
}

func (feature *Feature) describe(requestContext context.Context, found Resource) Response {
	response := Response{
		Identifier:     found.Identifier,
		Name:           found.Name,
		ParentID:       found.ParentID,
		ParentName:     found.ParentName,
		Specifications: found.Specifications,
		Location:       found.Location,
		Status:         found.Status,
		TypeID:         found.TypeID,
		SiteID:         found.SiteID,
		TypeName:       found.TypeName,
		TypeColour:     found.TypeColour,
	}

	// The Java service always reports an empty list here. Its Resource entity maps the
	// children with @OneToMany(mappedBy = "parent"), but every response measured from the
	// running service carries an empty subResourceIds, including for the switch that has
	// twenty-four ports. Clients such as the frontend build the tree from parentId
	// instead. The empty list is the contract, so it is reproduced rather than corrected.
	response.SubResourceIDs = []int64{}

	if found.SiteID != nil {
		if siteName := feature.directory.SiteName(requestContext, *found.SiteID); siteName != "" {
			response.SiteName = &siteName
		}
	}

	return response
}

func (feature *Feature) writeFailure(responseWriter http.ResponseWriter, failure error) {
	var notANumber numberExpected

	switch {
	case errors.Is(failure, ErrNotFound):
		wire.WriteStatusOnly(responseWriter, http.StatusNotFound)
	case errors.Is(failure, errAccessDenied):
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
	case errors.As(failure, &notANumber):
		web.WriteConversionFailure(responseWriter, notANumber.value)
	default:
		feature.logger.Error("serving resources failed", slog.String("error.message", failure.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
	}
}

var errAccessDenied = errors.New("the caller may not see resources in this site")

type numberExpected struct {
	value string
}

func (failure numberExpected) Error() string {
	return "expected a number, got " + failure.value
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
