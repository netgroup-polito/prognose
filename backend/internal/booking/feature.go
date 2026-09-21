package booking

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/identity"
	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

const activeResourceStatus = "ACTIVE"

// PeopleDirectory answers who somebody is, which sites they belong to and what they may do.
type PeopleDirectory interface {
	UserName(callContext context.Context, userID string) string
	UserSiteIDs(callContext context.Context, userID string) []string
	IsUserInSite(callContext context.Context, userID string, siteID string) bool
	IsUserSiteAdministrator(callContext context.Context, userID string, siteID string) bool
	HasGlobalAdministratorRole(callContext context.Context, userID string) bool
	HasRole(callContext context.Context, userID string, roleName string) bool
	SiteName(callContext context.Context, siteID string) string
	Person(callContext context.Context, userID string) (identity.Person, bool)
}

// Reader reads bookings from storage.
type Reader interface {
	ListActive(queryContext context.Context) ([]Booking, error)
	ListBySites(queryContext context.Context, siteIDs []string) ([]Booking, error)
	ListBySite(queryContext context.Context, siteID string) ([]Booking, error)
	ListByResource(queryContext context.Context, resourceID int64) ([]Booking, error)
	ListByOwner(queryContext context.Context, keycloakID string) ([]Booking, error)
	ListStartingBetween(queryContext context.Context, from time.Time, until time.Time) ([]Booking, error)
	FindByIdentifier(queryContext context.Context, identifier int64) (Booking, error)
	FindResource(queryContext context.Context, resourceID int64) (BookedResource, error)
	HasConflict(queryContext context.Context, resourceID int64, start time.Time, end time.Time,
		exceptBooking *int64) (bool, error)
}

// Response is one booking as the API returns it, with the members in the order the Java
// DTO declares them. The operating system and the provisioning members are left out
// because the Java mapper never copies them into a response.
type Response struct {
	Identifier       int64                `json:"id"`
	Title            *string              `json:"title,omitempty"`
	Description      *string              `json:"description,omitempty"`
	Start            wire.UTCMilliseconds `json:"start"`
	End              wire.UTCMilliseconds `json:"end"`
	ResourceID       int64                `json:"resourceId"`
	UserID           *string              `json:"userId,omitempty"`
	CustomParameters *string              `json:"customParameters,omitempty"`
	UserName         *string              `json:"userName,omitempty"`
	ResourceName     *string              `json:"resourceName,omitempty"`
}

// Feature serves the booking endpoints.
type Feature struct {
	store     Reader
	changes   Transactor
	directory PeopleDirectory
	logger    *slog.Logger
}

// NewFeature builds the feature from what it reads and what it changes.
func NewFeature(store Reader, changes Transactor, directory PeopleDirectory, logger *slog.Logger) *Feature {
	return &Feature{store: store, changes: changes, directory: directory, logger: logger}
}

// Register mounts the booking routes. The fixed paths come before the one with a
// placeholder so that they are not read as booking identifiers.
func (feature *Feature) Register(router web.Router) {
	router.Get("/events", feature.listBookings)
	router.Get("/events/my-events", feature.listMyBookings)
	router.Get("/events/check-conflicts", feature.checkConflicts)
	router.Get("/events/check-resource-availability", feature.checkResourceAvailability)
	router.Get("/events/{id}", feature.showBooking)
	router.Post("/events", feature.createBooking)
	router.Put("/events/{id}", feature.updateBooking)
	router.Delete("/events/{id}", feature.deleteBooking)
}

func (feature *Feature) listBookings(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())
	parameters := request.URL.Query()

	bookings, err := feature.selectBookings(request.Context(), caller.Subject,
		parameters.Get("siteId"), parameters.Get("resourceId"),
		parameters.Get("startDate"), parameters.Get("endDate"))
	if err != nil {
		feature.writeListFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, feature.describeAll(request.Context(), bookings))
}

func (feature *Feature) listMyBookings(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	bookings, err := feature.store.ListByOwner(request.Context(), caller.Subject)
	if err != nil {
		feature.writeListFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, feature.describeAll(request.Context(), bookings))
}

func (feature *Feature) showBooking(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	found, err := feature.store.FindByIdentifier(request.Context(), identifier)
	if err != nil {
		feature.writeListFailure(responseWriter, err)
		return
	}

	if !feature.maySee(request.Context(), caller.Subject, found) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, feature.describe(request.Context(), found))
}

func (feature *Feature) checkConflicts(responseWriter http.ResponseWriter, request *http.Request) {
	parameters := request.URL.Query()

	resourceID, ok := requiredNumber(responseWriter, parameters.Get("resourceId"), "resourceId")
	if !ok {
		return
	}
	start, ok := requiredInstant(responseWriter, parameters.Get("start"), "start")
	if !ok {
		return
	}
	end, ok := requiredInstant(responseWriter, parameters.Get("end"), "end")
	if !ok {
		return
	}

	var exceptBooking *int64
	if rawExcept := parameters.Get("eventId"); rawExcept != "" {
		excepted, err := strconv.ParseInt(rawExcept, 10, 64)
		if err != nil {
			web.WriteConversionFailure(responseWriter, rawExcept)
			return
		}
		exceptBooking = &excepted
	}

	if _, err := feature.store.FindResource(request.Context(), resourceID); err != nil {
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, "Resource not found"))
		return
	}

	conflicts, err := feature.store.HasConflict(request.Context(), resourceID, start, end, exceptBooking)
	if err != nil {
		feature.logger.Error("checking for conflicts failed", slog.String("error.message", err.Error()))
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError,
			wire.NewAPIResponse(false, "An unexpected error occurred: "+err.Error()))
		return
	}

	message := "No conflicts found"
	if conflicts {
		message = "The selected time period conflicts with existing bookings"
	}

	free := !conflicts
	_ = wire.WriteJSON(responseWriter, http.StatusOK, wire.NewAPIResponseWithData(true, message, &free))
}

func (feature *Feature) checkResourceAvailability(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	resourceID, ok := requiredNumber(responseWriter, request.URL.Query().Get("resourceId"), "resourceId")
	if !ok {
		return
	}

	available := feature.isAvailableForBooking(request.Context(), caller.Subject, resourceID)

	message := "Resource is available for booking"
	if !available {
		message = "Resource is not available for booking. Resource must be in ACTIVE state and you must have access to it."
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, wire.NewAPIResponseWithData(true, message, &available))
}

func (feature *Feature) isAvailableForBooking(requestContext context.Context, userID string, resourceID int64) bool {
	resource, err := feature.store.FindResource(requestContext, resourceID)
	if err != nil {
		return false
	}

	if resource.Status == nil || *resource.Status != activeResourceStatus {
		return false
	}

	return feature.directory.HasGlobalAdministratorRole(requestContext, userID) ||
		feature.directory.IsUserInSite(requestContext, userID, valueOrEmpty(resource.SiteID))
}

// selectBookings follows the order the Java controller uses to choose a query: a site
// wins over a resource, which wins over a period.
func (feature *Feature) selectBookings(requestContext context.Context, userID string,
	requestedSite string, requestedResource string, from string, until string) ([]Booking, error) {

	if requestedSite != "" {
		if !feature.directory.IsUserInSite(requestContext, userID, requestedSite) &&
			!feature.directory.HasGlobalAdministratorRole(requestContext, userID) {
			return nil, errAccessDenied
		}
		return feature.store.ListBySite(requestContext, requestedSite)
	}

	if requestedResource != "" {
		resourceID, err := strconv.ParseInt(requestedResource, 10, 64)
		if err != nil {
			return nil, conversionFailure{value: requestedResource}
		}

		resource, err := feature.store.FindResource(requestContext, resourceID)
		if err != nil {
			return nil, ErrResourceNotFound
		}

		if !feature.directory.HasGlobalAdministratorRole(requestContext, userID) &&
			!feature.directory.IsUserInSite(requestContext, userID, valueOrEmpty(resource.SiteID)) {
			return nil, errAccessDenied
		}

		return feature.store.ListByResource(requestContext, resourceID)
	}

	if from != "" && until != "" {
		startOfPeriod, err := wire.ParseInstant(from)
		if err != nil {
			return nil, instantConversionFailure{value: from}
		}
		endOfPeriod, err := wire.ParseInstant(until)
		if err != nil {
			return nil, instantConversionFailure{value: until}
		}

		bookings, err := feature.store.ListStartingBetween(requestContext, startOfPeriod, endOfPeriod)
		if err != nil {
			return nil, err
		}

		if feature.directory.HasGlobalAdministratorRole(requestContext, userID) {
			return bookings, nil
		}

		siteIDs := feature.directory.UserSiteIDs(requestContext, userID)
		withinSites := make([]Booking, 0, len(bookings))
		for _, found := range bookings {
			if slices.Contains(siteIDs, valueOrEmpty(found.ResourceSiteID)) {
				withinSites = append(withinSites, found)
			}
		}
		return withinSites, nil
	}

	if feature.directory.HasGlobalAdministratorRole(requestContext, userID) {
		return feature.store.ListActive(requestContext)
	}

	siteIDs := feature.directory.UserSiteIDs(requestContext, userID)
	if len(siteIDs) == 0 {
		return []Booking{}, nil
	}

	return feature.store.ListBySites(requestContext, siteIDs)
}

func (feature *Feature) maySee(requestContext context.Context, userID string, found Booking) bool {
	if valueOrEmpty(found.KeycloakID) == userID {
		return true
	}
	if feature.directory.HasGlobalAdministratorRole(requestContext, userID) {
		return true
	}

	return feature.directory.IsUserInSite(requestContext, userID, valueOrEmpty(found.ResourceSiteID))
}

func (feature *Feature) describeAll(requestContext context.Context, bookings []Booking) []Response {
	responses := make([]Response, 0, len(bookings))
	for _, found := range bookings {
		responses = append(responses, feature.describe(requestContext, found))
	}
	return responses
}

func (feature *Feature) describe(requestContext context.Context, found Booking) Response {
	response := Response{
		Identifier:       found.Identifier,
		Title:            found.Title,
		Description:      found.Description,
		Start:            wire.NewUTCMilliseconds(found.Start),
		End:              wire.NewUTCMilliseconds(found.End),
		ResourceID:       found.ResourceID,
		UserID:           found.KeycloakID,
		CustomParameters: found.CustomParameters,
		ResourceName:     found.ResourceName,
	}

	if found.KeycloakID != nil {
		if userName := feature.directory.UserName(requestContext, *found.KeycloakID); userName != "" {
			response.UserName = &userName
		}
	}

	return response
}

func (feature *Feature) writeListFailure(responseWriter http.ResponseWriter, failure error) {
	var notANumber conversionFailure
	var notAnInstant instantConversionFailure

	switch {
	case errors.Is(failure, ErrNotFound), errors.Is(failure, ErrResourceNotFound):
		wire.WriteStatusOnly(responseWriter, http.StatusNotFound)
	case errors.Is(failure, errAccessDenied):
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
	case errors.As(failure, &notANumber):
		web.WriteConversionFailure(responseWriter, notANumber.value)
	case errors.As(failure, &notAnInstant):
		web.WriteInstantConversionFailure(responseWriter, notAnInstant.value)
	default:
		feature.logger.Error("serving bookings failed", slog.String("error.message", failure.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
	}
}

func requiredNumber(responseWriter http.ResponseWriter, rawValue string, name string) (int64, bool) {
	if rawValue == "" {
		web.WriteMissingParameterFailure(responseWriter, name, "Long")
		return 0, false
	}

	number, err := strconv.ParseInt(rawValue, 10, 64)
	if err != nil {
		web.WriteConversionFailure(responseWriter, rawValue)
		return 0, false
	}

	return number, true
}

func requiredInstant(responseWriter http.ResponseWriter, rawValue string, name string) (time.Time, bool) {
	if rawValue == "" {
		web.WriteMissingParameterFailure(responseWriter, name, "ZonedDateTime")
		return time.Time{}, false
	}

	instant, err := wire.ParseInstant(rawValue)
	if err != nil {
		web.WriteInstantConversionFailure(responseWriter, rawValue)
		return time.Time{}, false
	}

	return instant, true
}

var errAccessDenied = errors.New("the caller may not see these bookings")

type conversionFailure struct {
	value string
}

func (failure conversionFailure) Error() string {
	return "expected a number, got " + failure.value
}

type instantConversionFailure struct {
	value string
}

func (failure instantConversionFailure) Error() string {
	return "expected an instant, got " + failure.value
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
