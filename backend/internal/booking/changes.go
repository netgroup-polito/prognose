package booking

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/javatext"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// The Java methods Spring names when a request arrives without a body at all. They appear
// in the answer word for word, so they are recorded rather than constructed.
const (
	createEventSignature = "public org.springframework.http.ResponseEntity<java.lang.Object> " +
		"it.polito.cloudresources.be.controller.EventController.createEvent(" +
		"it.polito.cloudresources.be.dto.EventDTO,org.springframework.security.core.Authentication)"

	updateEventSignature = "public org.springframework.http.ResponseEntity<java.lang.Object> " +
		"it.polito.cloudresources.be.controller.EventController.updateEvent(" +
		"java.lang.Long,it.polito.cloudresources.be.dto.EventDTO,org.springframework.security.core.Authentication)"
)

func (feature *Feature) createBooking(responseWriter http.ResponseWriter, request *http.Request) {
	wanted, readable := readRequest(responseWriter, request, createEventSignature)
	if !readable {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	var created Response
	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		booked, err := feature.book(request.Context(), workspace, wanted, caller.Subject)
		if err != nil {
			return err
		}
		created = feature.describe(request.Context(), booked)
		return nil
	})
	if err != nil {
		feature.writeChangeFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusCreated, created)
}

func (feature *Feature) updateBooking(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	wanted, readable := readRequest(responseWriter, request, updateEventSignature)
	if !readable {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	var updated Response
	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		changed, err := feature.rebook(request.Context(), workspace, identifier, wanted, caller.Subject)
		if err != nil {
			return err
		}
		updated = feature.describe(request.Context(), changed)
		return nil
	})

	if errors.Is(err, ErrNotFound) {
		wire.WriteStatusOnly(responseWriter, http.StatusNotFound)
		return
	}
	if err != nil {
		feature.writeChangeFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, updated)
}

func (feature *Feature) deleteBooking(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		return feature.cancel(request.Context(), workspace, identifier, caller.Subject)
	})

	switch {
	case errors.Is(err, ErrNotFound):
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, "Event not found"))
	case err != nil:
		feature.writeDeleteFailure(responseWriter, err)
	default:
		_ = wire.WriteJSON(responseWriter, http.StatusOK,
			wire.NewAPIResponse(true, "Event deleted successfully"))
	}
}

// book applies the rules a new booking has to satisfy, in the order the Java service
// applies them. The order is visible in the answers: a booking of a resource in
// maintenance during a busy period is refused for the conflict, not for the maintenance.
func (feature *Feature) book(requestContext context.Context, workspace Changing,
	wanted Request, callerID string) (Booking, error) {

	if wanted.End.Time.Before(wanted.Start.Time) {
		return Booking{}, errRefused{reason: "End time must be after start time"}
	}

	resource, err := workspace.Bookings.FindResource(requestContext, *wanted.ResourceID)
	if err != nil {
		return Booking{}, notFoundResource{identifier: *wanted.ResourceID}
	}

	if !feature.mayUseResource(requestContext, callerID, resource) {
		return Booking{}, errDenied{reason: "You don't have access to book this resource"}
	}

	conflicts, err := workspace.Bookings.HasConflict(requestContext, resource.Identifier,
		wanted.Start.Time, wanted.End.Time, nil)
	if err != nil {
		return Booking{}, err
	}
	if conflicts {
		return Booking{}, errRefused{reason: "The selected time period conflicts with existing bookings"}
	}

	if resource.Status == nil || *resource.Status != activeResourceStatus {
		return Booking{}, errRefused{
			reason: "Cannot book a resource that is not in ACTIVE state. Current state: " +
				valueOrEmpty(resource.Status)}
	}

	ownerID := callerID
	if wanted.UserID != nil {
		ownerID = *wanted.UserID
	}

	if ownerID != callerID {
		if err := feature.mayBookForSomebodyElse(requestContext, callerID, ownerID, resource); err != nil {
			return Booking{}, err
		}
	}

	if _, known := feature.directory.Person(requestContext, ownerID); !known {
		return Booking{}, notFoundUser{identifier: ownerID}
	}

	provisioning, err := feature.resolveProvisioning(requestContext, workspace, wanted, callerID,
		Provisioning{})
	if err != nil {
		return Booking{}, err
	}

	booked, err := workspace.Bookings.Add(requestContext, Booking{
		Title:            wanted.Title,
		Description:      wanted.Description,
		Start:            wanted.Start.Time,
		End:              wanted.End.Time,
		ResourceID:       resource.Identifier,
		ResourceName:     resource.Name,
		ResourceSiteID:   resource.SiteID,
		KeycloakID:       &ownerID,
		CustomParameters: wanted.CustomParameters,
	}, provisioning)
	if err != nil {
		return Booking{}, err
	}

	if err := feature.announceBooking(requestContext, workspace, wanted, ownerID, resource); err != nil {
		return Booking{}, err
	}

	siteName := feature.directory.SiteName(requestContext, valueOrEmpty(resource.SiteID))
	if err := workspace.Audit.Record(requestContext, auditlog.RecordedAction{
		Kind:       auditlog.KindUser,
		Action:     auditlog.ActionCreate,
		EntityType: "EVENT",
		EntityID:   javatext.Identifier(booked.Identifier),
		Details:    "User: " + callerID + " created event",
		SiteName:   siteName,
	}); err != nil {
		return Booking{}, err
	}

	return booked, nil
}

func (feature *Feature) rebook(requestContext context.Context, workspace Changing,
	identifier int64, wanted Request, callerID string) (Booking, error) {

	existing, err := workspace.Bookings.FindByIdentifier(requestContext, identifier)
	if err != nil {
		return Booking{}, err
	}

	if !feature.mayChange(requestContext, callerID, existing) {
		return Booking{}, errDenied{reason: "You don't have permission to update this event"}
	}

	resource, err := workspace.Bookings.FindResource(requestContext, existing.ResourceID)
	if err != nil {
		return Booking{}, err
	}

	if wanted.ResourceID != nil && *wanted.ResourceID != existing.ResourceID {
		wantedResource, err := workspace.Bookings.FindResource(requestContext, *wanted.ResourceID)
		if err != nil {
			return Booking{}, notFoundResource{}
		}

		if !feature.mayUseResource(requestContext, callerID, wantedResource) {
			return Booking{}, errDenied{reason: "You don't have access to the new resource"}
		}
		if wantedResource.Status == nil || *wantedResource.Status != activeResourceStatus {
			return Booking{}, errRefused{reason: "Cannot book a resource that is not in ACTIVE state."}
		}

		resource = wantedResource
		existing.ResourceID = wantedResource.Identifier
	} else if resource.Status == nil || *resource.Status != activeResourceStatus {
		return Booking{}, errRefused{
			reason: "Cannot update booking for a resource that is not in ACTIVE state."}
	}

	existing.ResourceName = resource.Name
	existing.ResourceSiteID = resource.SiteID

	if wanted.Title != nil {
		existing.Title = wanted.Title
	}
	if wanted.Description != nil {
		existing.Description = wanted.Description
	}

	stored, err := workspace.Bookings.FindStoredDetail(requestContext, identifier)
	if err != nil {
		return Booking{}, err
	}

	if wanted.OperatingSystemSelection != nil || wanted.OperatingSystem != nil {
		stored.Provisioning, err = feature.resolveProvisioning(requestContext, workspace, wanted,
			callerID, stored.Provisioning)
		if err != nil {
			return Booking{}, err
		}
	}

	if wanted.Start != nil {
		existing.Start = wanted.Start.Time
	}
	if wanted.End != nil {
		existing.End = wanted.End.Time
	}

	if existing.End.Before(existing.Start) {
		return Booking{}, errRefused{reason: "End time must be after start time"}
	}

	conflicts, err := workspace.Bookings.HasConflict(requestContext, existing.ResourceID,
		existing.Start, existing.End, &identifier)
	if err != nil {
		return Booking{}, err
	}
	if conflicts {
		return Booking{}, errRefused{reason: "The selected time period conflicts with existing bookings"}
	}

	if wanted.UserID != nil && *wanted.UserID != valueOrEmpty(existing.KeycloakID) {
		if err := feature.mayChangeOwner(requestContext, callerID, *wanted.UserID, resource); err != nil {
			return Booking{}, err
		}
		existing.KeycloakID = wanted.UserID
	}

	if err := workspace.Bookings.Replace(requestContext, existing, stored.Provisioning); err != nil {
		return Booking{}, err
	}

	siteName := feature.directory.SiteName(requestContext, valueOrEmpty(resource.SiteID))
	if err := workspace.Audit.Record(requestContext, auditlog.RecordedAction{
		Kind:       auditlog.KindUser,
		Action:     auditlog.ActionUpdate,
		EntityType: "EVENT",
		EntityID:   javatext.Identifier(identifier),
		Details:    "User: " + callerID + " updated event to: " + describeForAudit(existing, stored),
		SiteName:   siteName,
	}); err != nil {
		return Booking{}, err
	}

	return existing, nil
}

func (feature *Feature) cancel(requestContext context.Context, workspace Changing,
	identifier int64, callerID string) error {

	existing, err := workspace.Bookings.FindByIdentifier(requestContext, identifier)
	if err != nil {
		return err
	}

	if !feature.mayChange(requestContext, callerID, existing) {
		return errDenied{reason: "You don't have permission to delete this event"}
	}

	siteName := feature.directory.SiteName(requestContext, valueOrEmpty(existing.ResourceSiteID))

	if err := workspace.Bookings.MarkDeleted(requestContext, identifier); err != nil {
		return err
	}

	return workspace.Audit.Record(requestContext, auditlog.RecordedAction{
		Kind:       auditlog.KindUser,
		Action:     auditlog.ActionDelete,
		EntityType: "EVENT",
		EntityID:   javatext.Identifier(identifier),
		Details: "User: " + callerID + " marked event for deletion: " +
			valueOrEmpty(existing.Title),
		SiteName: siteName,
	})
}

// announceBooking notifies the administrators, which in practice notifies nobody: the role
// the Java service looks for does not exist in the realm. See backend-next-steps.md
// section 9; the call is kept so that the notifications table stays identical.
func (feature *Feature) announceBooking(requestContext context.Context, workspace Changing,
	wanted Request, ownerID string, resource BookedResource) error {

	bookedBy := "Unknown user"
	if person, known := feature.directory.Person(requestContext, ownerID); known {
		bookedBy = valueOrEmpty(person.FirstName) + " " + valueOrEmpty(person.LastName)
	}

	return workspace.Announce.ToAdministrators(requestContext,
		"New booking created for "+valueOrEmpty(resource.Name)+" by "+bookedBy,
		"New booking from "+javatext.Offset(wanted.Start.Time)+
			" to "+javatext.Offset(wanted.End.Time))
}

func (feature *Feature) mayUseResource(requestContext context.Context, userID string,
	resource BookedResource) bool {

	return feature.directory.HasGlobalAdministratorRole(requestContext, userID) ||
		feature.directory.IsUserInSite(requestContext, userID, valueOrEmpty(resource.SiteID))
}

func (feature *Feature) mayChange(requestContext context.Context, userID string, existing Booking) bool {
	if valueOrEmpty(existing.KeycloakID) == userID {
		return true
	}
	if feature.directory.HasGlobalAdministratorRole(requestContext, userID) {
		return true
	}

	return feature.directory.IsUserSiteAdministrator(requestContext, userID,
		valueOrEmpty(existing.ResourceSiteID))
}

func (feature *Feature) mayBookForSomebodyElse(requestContext context.Context, callerID string,
	ownerID string, resource BookedResource) error {

	siteID := valueOrEmpty(resource.SiteID)

	if !feature.directory.HasGlobalAdministratorRole(requestContext, callerID) &&
		!feature.directory.IsUserSiteAdministrator(requestContext, callerID, siteID) {
		return errDenied{reason: "Only administrators can create bookings for other users"}
	}

	if !feature.directory.IsUserInSite(requestContext, ownerID, siteID) {
		return errRefused{reason: "The user must be a member of the resource's site to book it"}
	}

	return nil
}

func (feature *Feature) mayChangeOwner(requestContext context.Context, callerID string,
	ownerID string, resource BookedResource) error {

	siteID := valueOrEmpty(resource.SiteID)

	if !feature.directory.HasGlobalAdministratorRole(requestContext, callerID) &&
		!feature.directory.IsUserSiteAdministrator(requestContext, callerID, siteID) {
		return errDenied{reason: "Only administrators can change the booking owner"}
	}

	if _, known := feature.directory.Person(requestContext, ownerID); !known {
		return notFoundUser{identifier: ownerID}
	}

	if !feature.directory.IsUserInSite(requestContext, ownerID, siteID) {
		return errRefused{reason: "The new user must be a member of the resource's site"}
	}

	return nil
}

// readRequest decodes and validates a booking payload, answering the way Java does when it
// cannot: a 500 carrying the parser's complaint for unreadable JSON, and a 400 carrying one
// message per rejected member otherwise.
func readRequest(responseWriter http.ResponseWriter, request *http.Request, javaSignature string) (Request, bool) {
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

	return wanted, true
}

// writeChangeFailure maps a refused change to the status the Java controller answers with.
// An unsupported request becomes a 500 because Java raises IllegalArgumentException for it,
// which none of the controller's handlers catch; RECORDED-BEHAVIOUR.md records it.
func (feature *Feature) writeChangeFailure(responseWriter http.ResponseWriter, failure error) {
	var denied errDenied
	var refused errRefused
	var unsupported errUnsupportedRequest
	var missingResource notFoundResource
	var missingUser notFoundUser

	switch {
	case errors.As(failure, &denied):
		_ = wire.WriteJSON(responseWriter, http.StatusForbidden,
			wire.NewAPIResponse(false, denied.reason))
	case errors.As(failure, &refused):
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponse(false, refused.reason))
	case errors.As(failure, &missingResource):
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, missingResource.Error()))
	case errors.As(failure, &missingUser):
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, missingUser.Error()))
	case errors.Is(failure, ErrIsoImageNotFound), errors.Is(failure, ErrFavouriteNotFound):
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, failure.Error()))
	case errors.As(failure, &unsupported):
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError,
			wire.NewAPIResponse(false, "Unexpected error: "+unsupported.reason))
	default:
		feature.logger.Error("changing a booking failed", slog.String("error.message", failure.Error()))
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError,
			wire.NewAPIResponse(false, "Unexpected error: "+failure.Error()))
	}
}

// writeDeleteFailure answers the way the delete handler does, which catches only a denial
// and turns everything else into a 500.
func (feature *Feature) writeDeleteFailure(responseWriter http.ResponseWriter, failure error) {
	var denied errDenied

	if errors.As(failure, &denied) {
		_ = wire.WriteJSON(responseWriter, http.StatusForbidden,
			wire.NewAPIResponse(false, denied.reason))
		return
	}

	feature.logger.Error("deleting a booking failed", slog.String("error.message", failure.Error()))
	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError,
		wire.NewAPIResponse(false, "Unexpected error: "+reasonOf(failure)))
}

type notFoundResource struct {
	identifier int64
}

func (failure notFoundResource) Error() string {
	if failure.identifier == 0 {
		return "Resource not found"
	}
	return "Resource not found with ID: " + javatext.Identifier(failure.identifier)
}

type notFoundUser struct {
	identifier string
}

func (failure notFoundUser) Error() string {
	return "User not found with Keycloak ID: " + failure.identifier
}
