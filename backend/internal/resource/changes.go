package resource

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/javatext"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

const (
	nameLimit           = 100
	specificationsLimit = 255
	locationLimit       = 100

	defaultStatus   = "ACTIVE"
	unknownSiteName = "Unknown site"
)

// The Java methods Spring names when a request arrives without a body at all.
const (
	createResourceSignature = "public org.springframework.http.ResponseEntity<it.polito.cloudresources.be.dto.ResourceDTO> " +
		"it.polito.cloudresources.be.controller.ResourceController.createResource(" +
		"it.polito.cloudresources.be.dto.ResourceDTO,org.springframework.security.core.Authentication)"

	updateResourceSignature = "public org.springframework.http.ResponseEntity<it.polito.cloudresources.be.dto.ResourceDTO> " +
		"it.polito.cloudresources.be.controller.ResourceController.updateResource(" +
		"java.lang.Long,it.polito.cloudresources.be.dto.ResourceDTO,org.springframework.security.core.Authentication)"
)

// Request is a resource as a caller sends it.
type Request struct {
	Name           *string `json:"name"`
	ParentID       *int64  `json:"parentId"`
	Specifications *string `json:"specs"`
	Location       *string `json:"location"`
	Status         *string `json:"status"`
	TypeID         *int64  `json:"typeId"`
	SiteID         *string `json:"siteId"`
}

// Validate returns the messages the Java bean validation produces for a resource.
func (wanted Request) Validate() wire.ValidationFailures {
	failures := wire.ValidationFailures{}

	switch {
	case wire.IsBlank(wanted.Name):
		failures["name"] = "Name is required"
	case wire.TooLong(wanted.Name, nameLimit):
		failures["name"] = "Name cannot exceed 100 characters"
	}

	switch {
	case wire.IsBlank(wanted.Specifications):
		failures["specs"] = "Specifications are required"
	case wire.TooLong(wanted.Specifications, specificationsLimit):
		failures["specs"] = "Specifications cannot exceed 255 characters"
	}

	switch {
	case wire.IsBlank(wanted.Location):
		failures["location"] = "Location is required"
	case wire.TooLong(wanted.Location, locationLimit):
		failures["location"] = "Location cannot exceed 100 characters"
	}

	if wanted.TypeID == nil {
		failures["typeId"] = "Resource type is required"
	}
	if wanted.SiteID == nil {
		failures["siteId"] = "Resource siteId is required"
	}

	return failures
}

// statusOrDefault is the state a payload asks for. The Java DTO starts life as ACTIVE, so
// a payload that says nothing about the status creates an active resource.
func (wanted Request) statusOrDefault() *string {
	if wanted.Status == nil {
		active := defaultStatus
		return &active
	}
	return wanted.Status
}

func (feature *Feature) createResource(responseWriter http.ResponseWriter, request *http.Request) {
	wanted, readable := readRequest(responseWriter, request, createResourceSignature)
	if !readable {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	var created Response
	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		if !feature.mayChangeSite(request.Context(), caller.Subject, valueOrEmpty(wanted.SiteID)) {
			return errDenied{reason: "You don't have permission to create resources in this site"}
		}

		if err := feature.checkTypeExists(request.Context(), workspace, wanted.TypeID); err != nil {
			return err
		}

		added, err := workspace.Resources.Add(request.Context(), Resource{
			Name:           wanted.Name,
			ParentID:       feature.parentThatExists(request.Context(), workspace, wanted.ParentID),
			Specifications: wanted.Specifications,
			Location:       wanted.Location,
			Status:         wanted.statusOrDefault(),
			TypeID:         wanted.TypeID,
			SiteID:         wanted.SiteID,
		})
		if err != nil {
			return err
		}

		if err := feature.record(request.Context(), workspace, auditlog.ActionCreate, added,
			"Admin "+caller.Subject+"created resource "+valueOrEmpty(added.Name)+
				" in site "+valueOrEmpty(added.SiteID)+"(id: "+javatext.Identifier(added.Identifier)); err != nil {
			return err
		}

		stored, err := workspace.Resources.FindByIdentifier(request.Context(), added.Identifier)
		if err != nil {
			return err
		}

		created = feature.describe(request.Context(), stored)
		return nil
	})
	if err != nil {
		feature.writeChangeFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusCreated, created)
}

// updateResource checks the caller against the site named in the payload rather than the
// site the resource is in, which is what the Java service does. A site administrator can
// therefore move any resource in the deployment into their own site. The behaviour is
// reproduced deliberately; the fix is to check the site the resource is in as well.
func (feature *Feature) updateResource(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	wanted, readable := readRequest(responseWriter, request, updateResourceSignature)
	if !readable {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	var updated Response
	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		if !feature.mayChangeSite(request.Context(), caller.Subject, valueOrEmpty(wanted.SiteID)) {
			return errDenied{reason: "You don't have permission to update resources in this site"}
		}

		existing, err := workspace.Resources.FindByIdentifier(request.Context(), identifier)
		if err != nil {
			return err
		}

		if err := feature.checkTypeExists(request.Context(), workspace, wanted.TypeID); err != nil {
			return err
		}

		changed := Resource{
			Identifier:     identifier,
			Name:           wanted.Name,
			ParentID:       feature.parentThatExists(request.Context(), workspace, wanted.ParentID),
			Specifications: wanted.Specifications,
			Location:       wanted.Location,
			Status:         wanted.statusOrDefault(),
			TypeID:         wanted.TypeID,
			SiteID:         wanted.SiteID,
		}

		if err := workspace.Resources.Replace(request.Context(), changed); err != nil {
			return err
		}

		if err := feature.record(request.Context(), workspace, auditlog.ActionUpdate, changed,
			"Admin "+caller.Subject+" updated resource to: "+describeForAudit(changed)); err != nil {
			return err
		}

		if valueOrEmpty(existing.Status) != valueOrEmpty(changed.Status) {
			if err := feature.announceStatusChange(request.Context(), workspace, changed,
				valueOrEmpty(existing.Status)); err != nil {
				return err
			}
		}

		stored, err := workspace.Resources.FindByIdentifier(request.Context(), identifier)
		if err != nil {
			return err
		}

		updated = feature.describe(request.Context(), stored)
		return nil
	})
	if err != nil {
		feature.writeChangeFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, updated)
}

func (feature *Feature) updateResourceStatus(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	rawStatus := request.URL.Query().Get("status")
	if rawStatus == "" {
		web.WriteMissingParameterFailure(responseWriter, "status", "ResourceStatus")
		return
	}
	if !slices.Contains(KnownStatuses, rawStatus) {
		web.WriteEnumConversionFailure(responseWriter, rawStatus,
			"it.polito.cloudresources.be.model.ResourceStatus")
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	var updated Response
	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		existing, err := workspace.Resources.FindByIdentifier(request.Context(), identifier)
		if err != nil {
			return err
		}

		if !feature.mayChangeSite(request.Context(), caller.Subject, valueOrEmpty(existing.SiteID)) {
			return errDenied{reason: "You don't have permission to update resources in this site"}
		}

		previousStatus := valueOrEmpty(existing.Status)
		if err := workspace.Resources.SetStatus(request.Context(), identifier, rawStatus); err != nil {
			return err
		}
		existing.Status = &rawStatus

		if err := feature.record(request.Context(), workspace, auditlog.ActionUpdate, existing,
			"Admin "+caller.Subject+"updated resource status to: "+rawStatus); err != nil {
			return err
		}

		if err := feature.announceStatusChange(request.Context(), workspace, existing, previousStatus); err != nil {
			return err
		}

		updated = feature.describe(request.Context(), existing)
		return nil
	})
	if err != nil {
		feature.writeChangeFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, updated)
}

// deleteResource removes a resource and everything attached to it: its bookings, which are
// deleted outright rather than marked deleted, its webhook logs, and its children, one at
// a time and from the leaves upwards.
func (feature *Feature) deleteResource(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		return feature.removeResource(request.Context(), workspace, identifier, caller.Subject)
	})

	switch {
	case errors.Is(err, ErrNotFound):
		wire.WriteStatusOnly(responseWriter, http.StatusNotFound)
	case isDenial(err):
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
	case err != nil:
		feature.logger.Error("deleting a resource failed", slog.String("error.message", err.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
	default:
		_ = wire.WriteJSON(responseWriter, http.StatusOK,
			wire.NewAPIResponse(true, "Resource deleted successfully"))
	}
}

func (feature *Feature) removeResource(requestContext context.Context, workspace Changing,
	identifier int64, callerID string) error {

	existing, err := workspace.Resources.FindByIdentifier(requestContext, identifier)
	if err != nil {
		return err
	}

	if !feature.mayChangeSite(requestContext, callerID, valueOrEmpty(existing.SiteID)) {
		return errDenied{reason: "You don't have permission to delete resources in this site"}
	}

	owners, bookings, err := workspace.Resources.BookingOwnersAfter(requestContext, identifier, time.Now())
	if err != nil {
		return err
	}

	if bookings > 0 {
		if err := workspace.Resources.RemoveBookingsOf(requestContext, identifier); err != nil {
			return err
		}

		for _, owner := range owners {
			if err := workspace.Announce.ToPerson(requestContext, owner,
				"Booking cancelled: Resource "+valueOrEmpty(existing.Name)+" has been removed",
				"ERROR"); err != nil {
				return err
			}
		}
	}

	children, err := workspace.Resources.ChildrenOf(requestContext, identifier)
	if err != nil {
		return err
	}
	for _, child := range children {
		if err := feature.removeResource(requestContext, workspace, child.Identifier, callerID); err != nil {
			return err
		}
	}

	if err := workspace.Resources.DetachWebhooks(requestContext, identifier); err != nil {
		return err
	}

	if err := workspace.Resources.Remove(requestContext, identifier); err != nil {
		return err
	}

	if err := feature.record(requestContext, workspace, auditlog.ActionDelete, existing,
		"Admin "+callerID+" deleted resource: "+describeForAudit(existing)); err != nil {
		return err
	}

	return workspace.Announce.ToAdministrators(requestContext, "Resource deleted",
		"Resource "+valueOrEmpty(existing.Name)+" has been deleted from the system")
}

// announceStatusChange tells the administrators that a resource changed state, and the
// people with a booking still to come whether they lost or regained it.
func (feature *Feature) announceStatusChange(requestContext context.Context, workspace Changing,
	resource Resource, previousStatus string) error {

	newStatus := valueOrEmpty(resource.Status)
	if previousStatus == newStatus {
		return nil
	}

	if err := workspace.Announce.ToAdministrators(requestContext, "Resource status changed",
		"Resource "+valueOrEmpty(resource.Name)+" status changed from "+previousStatus+
			" to "+newStatus); err != nil {
		return err
	}

	becameUnusable := previousStatus == defaultStatus &&
		(newStatus == "MAINTENANCE" || newStatus == "UNAVAILABLE")
	becameUsable := (previousStatus == "MAINTENANCE" || previousStatus == "UNAVAILABLE") &&
		newStatus == defaultStatus

	if !becameUnusable && !becameUsable {
		return nil
	}

	owners, _, err := workspace.Resources.BookingOwnersAfter(requestContext, resource.Identifier, time.Now())
	if err != nil {
		return err
	}

	for _, owner := range owners {
		message := "Resource available: " + valueOrEmpty(resource.Name) + " is now active"
		kind := "SUCCESS"

		if becameUnusable {
			message = "Resource unavailable: " + valueOrEmpty(resource.Name) + " is now " +
				strings.ToLower(newStatus)
			kind = "WARNING"
		}

		if err := workspace.Announce.ToPerson(requestContext, owner, message, kind); err != nil {
			return err
		}
	}

	return nil
}

func (feature *Feature) checkTypeExists(requestContext context.Context, workspace Changing,
	typeID *int64) error {

	if typeID == nil {
		return nil
	}

	exists, err := workspace.Resources.ResourceTypeExists(requestContext, *typeID)
	if err != nil {
		return err
	}
	if !exists {
		return errTypeNotFound{identifier: *typeID}
	}

	return nil
}

// parentThatExists returns the parent to store. A parent that does not exist is quietly
// left out, because the Java mapper attaches the parent only when it finds one.
func (feature *Feature) parentThatExists(requestContext context.Context, workspace Changing,
	parentID *int64) *int64 {

	if parentID == nil {
		return nil
	}

	if _, err := workspace.Resources.FindByIdentifier(requestContext, *parentID); err != nil {
		return nil
	}

	return parentID
}

func (feature *Feature) record(requestContext context.Context, workspace Changing,
	action auditlog.Action, resource Resource, details string) error {

	siteName := feature.directory.SiteName(requestContext, valueOrEmpty(resource.SiteID))
	if siteName == "" {
		siteName = unknownSiteName
	}

	return workspace.Audit.Record(requestContext, auditlog.RecordedAction{
		Kind:       auditlog.KindAdministrator,
		Action:     action,
		EntityType: "RESOURCE",
		EntityID:   javatext.Identifier(resource.Identifier),
		Details:    details,
		SiteName:   siteName,
	})
}

func (feature *Feature) mayChangeSite(requestContext context.Context, userID string, siteID string) bool {
	return feature.directory.HasGlobalAdministratorRole(requestContext, userID) ||
		feature.directory.IsUserSiteAdministrator(requestContext, userID, siteID)
}

// writeChangeFailure answers the way the create, update and status handlers do. None of
// them catches anything, so a denial reaches the global handler, which prefixes it, and a
// missing resource becomes a bare 404 from the Optional the handler maps.
func (feature *Feature) writeChangeFailure(responseWriter http.ResponseWriter, failure error) {
	var denied errDenied
	var missingType errTypeNotFound

	switch {
	case errors.As(failure, &denied):
		_ = wire.WriteJSON(responseWriter, http.StatusForbidden,
			wire.NewAPIResponse(false, "Access denied: "+denied.reason))
	case errors.Is(failure, ErrNotFound):
		wire.WriteStatusOnly(responseWriter, http.StatusNotFound)
	case errors.As(failure, &missingType):
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, missingType.Error()))
	default:
		feature.logger.Error("changing a resource failed", slog.String("error.message", failure.Error()))
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError,
			wire.NewAPIResponse(false, "An unexpected error occurred: "+failure.Error()))
	}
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

	return wanted, true
}

// describeForAudit reproduces Resource.toString, which the audit details repeat.
func describeForAudit(resource Resource) string {
	return "Resource{" +
		"id=" + javatext.Identifier(resource.Identifier) +
		", name='" + javatext.Text(resource.Name) + "'" +
		", specs='" + javatext.Text(resource.Specifications) + "'" +
		", location='" + javatext.Text(resource.Location) + "'" +
		", status=" + javatext.Text(resource.Status) +
		", siteId='" + javatext.Text(resource.SiteID) + "'" +
		", typeId=" + javatext.Number(resource.TypeID) +
		", parentId=" + javatext.Number(resource.ParentID) +
		"}"
}

func isDenial(failure error) bool {
	var denied errDenied
	return errors.As(failure, &denied)
}

type errDenied struct {
	reason string
}

func (failure errDenied) Error() string {
	return failure.reason
}

type errTypeNotFound struct {
	identifier int64
}

func (failure errTypeNotFound) Error() string {
	return "Resource type not found with ID: " + javatext.Identifier(failure.identifier)
}
