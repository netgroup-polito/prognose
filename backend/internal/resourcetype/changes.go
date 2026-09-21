package resourcetype

import (
	"context"
	"errors"
	"net/http"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/javatext"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

const (
	nameLimit   = 50
	colourLimit = 7

	unknownSiteName = "Unknown site"
)

// The Java methods Spring names when a request arrives without a body at all.
const (
	createResourceTypeSignature = "public org.springframework.http.ResponseEntity<it.polito.cloudresources.be.dto.ResourceTypeDTO> " +
		"it.polito.cloudresources.be.controller.ResourceTypeController.createResourceType(" +
		"it.polito.cloudresources.be.dto.ResourceTypeDTO,org.springframework.security.core.Authentication)"

	updateResourceTypeSignature = "public org.springframework.http.ResponseEntity<it.polito.cloudresources.be.dto.ResourceTypeDTO> " +
		"it.polito.cloudresources.be.controller.ResourceTypeController.updateResourceType(" +
		"java.lang.Long,it.polito.cloudresources.be.dto.ResourceTypeDTO,org.springframework.security.core.Authentication)"
)

// Request is a resource type as a caller sends it.
type Request struct {
	Name             *string `json:"name"`
	Colour           *string `json:"color"`
	SiteID           *string `json:"siteId"`
	CustomParameters *string `json:"customParameters"`
}

// Validate returns the messages the Java bean validation produces for a resource type.
func (wanted Request) Validate() wire.ValidationFailures {
	failures := wire.ValidationFailures{}

	switch {
	case wire.IsBlank(wanted.Name):
		failures["name"] = "Name is required"
	case wire.TooLong(wanted.Name, nameLimit):
		failures["name"] = "Name cannot exceed 50 characters"
	}

	if wire.TooLong(wanted.Colour, colourLimit) {
		failures["color"] = "Color should be in hex format (e.g. #FF5733)"
	}

	return failures
}

func (feature *Feature) createResourceType(responseWriter http.ResponseWriter, request *http.Request) {
	wanted, readable := readRequest(responseWriter, request, createResourceTypeSignature)
	if !readable {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	var created Response
	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		if !feature.mayChangeSite(request.Context(), caller.Subject, valueOrEmpty(wanted.SiteID)) {
			return errAccessDenied
		}

		if wire.IsBlank(wanted.SiteID) {
			return errEntityRejected
		}

		added, err := workspace.ResourceTypes.Add(request.Context(), ResourceType{
			Name:             wanted.Name,
			Colour:           wanted.Colour,
			SiteID:           wanted.SiteID,
			CustomParameters: wanted.CustomParameters,
		})
		if err != nil {
			return err
		}

		if err := feature.record(request.Context(), workspace, auditlog.ActionCreate, added,
			"Admin "+caller.Subject+" created resource type: "+describeForAudit(added)); err != nil {
			return err
		}

		created = feature.describe(request.Context(), added)
		return nil
	})
	if err != nil {
		feature.writeFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusCreated, created)
}

func (feature *Feature) updateResourceType(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	wanted, readable := readRequest(responseWriter, request, updateResourceTypeSignature)
	if !readable {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	var updated Response
	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		existing, err := workspace.ResourceTypes.FindByIdentifier(request.Context(), identifier)
		if err != nil {
			return err
		}

		if !feature.mayChangeSite(request.Context(), caller.Subject, valueOrEmpty(existing.SiteID)) {
			return errAccessDenied
		}

		existing.Name = wanted.Name
		existing.Colour = wanted.Colour
		existing.CustomParameters = wanted.CustomParameters

		if err := workspace.ResourceTypes.Replace(request.Context(), existing); err != nil {
			return err
		}

		if err := feature.record(request.Context(), workspace, auditlog.ActionUpdate, existing,
			"Admin "+caller.Subject+" updated resource type to: "+describeForAudit(existing)); err != nil {
			return err
		}

		updated = feature.describe(request.Context(), existing)
		return nil
	})
	if err != nil {
		feature.writeFailure(responseWriter, err)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, updated)
}

// deleteResourceType refuses a type that is still in use before it checks who is asking,
// which is the order the Java service uses: a plain user deleting a type in use is told
// about the resources rather than about the permission.
func (feature *Feature) deleteResourceType(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	err := feature.changes.Within(request.Context(), func(workspace Changing) error {
		existing, err := workspace.ResourceTypes.FindByIdentifier(request.Context(), identifier)
		if err != nil {
			return err
		}

		inUse, err := workspace.ResourceTypes.IsInUse(request.Context(), identifier)
		if err != nil {
			return err
		}
		if inUse {
			return errStillInUse
		}

		if !feature.mayChangeSite(request.Context(), caller.Subject, valueOrEmpty(existing.SiteID)) {
			return errAccessDenied
		}

		if err := workspace.ResourceTypes.Remove(request.Context(), identifier); err != nil {
			return err
		}

		return feature.record(request.Context(), workspace, auditlog.ActionDelete, existing,
			"Admin "+caller.Subject+" deleted resource type: "+describeForAudit(existing))
	})

	if errors.Is(err, errStillInUse) {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest, wire.NewAPIResponse(false,
			"Resource type can't be deleted, a resource using this resource type exists"))
		return
	}
	if err != nil {
		feature.writeFailure(responseWriter, err)
		return
	}

	wire.WriteStatusOnly(responseWriter, http.StatusNoContent)
}

func (feature *Feature) record(requestContext context.Context, workspace Changing,
	action auditlog.Action, resourceType ResourceType, details string) error {

	return workspace.Audit.Record(requestContext, auditlog.RecordedAction{
		Kind:       auditlog.KindAdministrator,
		Action:     action,
		EntityType: "RESOURCE-TYPE",
		EntityID:   javatext.Identifier(resourceType.Identifier),
		Details:    details,
		SiteName:   feature.siteNameOf(requestContext, valueOrEmpty(resourceType.SiteID)),
	})
}

// siteNameOf names the site, or says the site is unknown, as the Java service does when
// Keycloak has no group with that identifier.
func (feature *Feature) siteNameOf(requestContext context.Context, siteID string) string {
	if siteName := feature.directory.SiteName(requestContext, siteID); siteName != "" {
		return siteName
	}
	return unknownSiteName
}

func (feature *Feature) mayChangeSite(requestContext context.Context, userID string, siteID string) bool {
	return feature.directory.HasGlobalAdministratorRole(requestContext, userID) ||
		feature.directory.IsUserSiteAdministrator(requestContext, userID, siteID)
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

// describeForAudit reproduces ResourceType.toString, which the audit details repeat. The
// custom parameters are not part of it.
func describeForAudit(resourceType ResourceType) string {
	return "ResourceType{" +
		"id=" + javatext.Identifier(resourceType.Identifier) +
		", name='" + javatext.Text(resourceType.Name) + "'" +
		", color='" + javatext.Text(resourceType.Colour) + "'" +
		", siteId='" + javatext.Text(resourceType.SiteID) + "'" +
		"}"
}

var errStillInUse = errors.New("a resource of this type still exists")

// errEntityRejected is a row the stored entity refuses even though the payload passed
// validation. ResourceType declares @NotBlank on its site, which Hibernate checks when it
// saves, so a resource type with no site fails after the request was accepted. The
// controller has no handler for it, so the answer is a bare 500; RECORDED-BEHAVIOUR.md has
// the measurement.
var errEntityRejected = errors.New("the stored resource type refuses these values")
