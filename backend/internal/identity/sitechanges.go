package identity

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// createSite makes a new site. Anybody with a token may do it: the Java handler checks
// nobody, and the caller becomes its administrator. A site that is not private takes in
// everybody in the realm.
func (feature *Feature) createSite(responseWriter http.ResponseWriter, request *http.Request) {
	var wanted SiteRequest
	if err := web.ReadJSONBody(request, &wanted, createSiteSignature); err != nil {
		web.WriteUnreadableBodyFailure(responseWriter, err)
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()

	private := request.URL.Query().Get("isPrivate") == "true"

	siteID, err := feature.directory.AddSite(requestContext, valueOrEmpty(wanted.Name),
		valueOrEmpty(wanted.Description), private)
	if err != nil || siteID == "" {
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	feature.directory.GrantRole(requestContext,
		caller.Subject, SiteAdministratorRoleName(valueOrEmpty(wanted.Name)))

	if private {
		feature.directory.AddPersonToSite(requestContext, caller.Subject, siteID)
	}

	if err := feature.audit.Record(requestContext, auditlog.RecordedAction{
		Kind:       auditlog.KindAdministrator,
		Action:     auditlog.ActionCreate,
		EntityType: "site",
		EntityID:   siteID,
		Details:    "Created site: " + valueOrEmpty(wanted.Name),
		SiteName:   valueOrEmpty(wanted.Name),
	}); err != nil {
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	memberCount := feature.directory.MemberCountOf(requestContext, siteID)

	created, known := feature.directory.SiteByIdentifier(requestContext, siteID)
	if !known {
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}
	created.MemberCount = memberCount

	_ = wire.WriteJSON(responseWriter, http.StatusCreated, describeSite(created))
}

// removeSite deletes a site once everything inside it has gone: its bookings, then its
// resources, then its resource types. The Java service does the same, one call at a time.
func (feature *Feature) removeSite(responseWriter http.ResponseWriter, request *http.Request) {
	siteID := web.PathValue(request, "id")
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()

	site, known := feature.directory.SiteByIdentifier(requestContext, siteID)
	if !known {
		// ResponseEntity.status(NOT_FOUND).body(message) with a plain String, so Spring
		// writes text rather than JSON here.
		web.WriteText(responseWriter, http.StatusNotFound, "Group not found")
		return
	}

	siteName := valueOrEmpty(site.Name)

	if !containsText(feature.directory.AdministeredSiteNames(requestContext, caller.Subject), siteName) &&
		!feature.directory.HasGlobalAdministratorRole(requestContext, caller.Subject) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	if err := feature.contents.EmptySite(requestContext, siteID, caller.Subject); err != nil {
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	if !feature.directory.RemoveSite(requestContext, siteID) {
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	if err := feature.audit.Record(requestContext, auditlog.RecordedAction{
		Kind:       auditlog.KindAdministrator,
		Action:     auditlog.ActionDelete,
		EntityType: "site",
		EntityID:   siteID,
		Details:    "Deleted site: " + siteName,
		SiteName:   siteName,
	}); err != nil {
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	wire.WriteStatusOnly(responseWriter, http.StatusNoContent)
}

func (feature *Feature) addPersonToSite(responseWriter http.ResponseWriter, request *http.Request) {
	siteID, userID := web.PathValue(request, "id"), web.PathValue(request, "userId")
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()

	if !feature.maySettleSiteMembership(requestContext, caller.Subject, siteID) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	if !feature.directory.AddPersonToSite(requestContext, userID, siteID) {
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	if err := feature.audit.Record(requestContext, auditlog.RecordedAction{
		Kind:       auditlog.KindAdministrator,
		Action:     auditlog.ActionUpdate,
		EntityType: "SITE-USER",
		EntityID:   siteID,
		Details:    "Added user " + userID + " to site " + siteID,
		SiteName:   feature.siteNameOrUnknown(requestContext, siteID),
	}); err != nil {
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	wire.WriteStatusOnly(responseWriter, http.StatusOK)
}

func (feature *Feature) removePersonFromSite(responseWriter http.ResponseWriter, request *http.Request) {
	siteID, userID := web.PathValue(request, "id"), web.PathValue(request, "userId")
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()

	if !feature.maySettleSiteMembership(requestContext, caller.Subject, siteID) {
		_ = wire.WriteJSON(responseWriter, http.StatusForbidden,
			wire.NewAPIResponse(false, "User can't remove users from this site"))
		return
	}

	if !feature.directory.RemovePersonFromSite(requestContext, userID, siteID) {
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError,
			wire.NewAPIResponse(false, "Error removing the user from the site, please try again"))
		return
	}

	if err := feature.audit.Record(requestContext, auditlog.RecordedAction{
		Kind:       auditlog.KindAdministrator,
		Action:     auditlog.ActionDelete,
		EntityType: "SITE-USER",
		EntityID:   siteID,
		Details:    "Deleted user " + userID + " from site " + siteID,
		SiteName:   feature.siteNameOrUnknown(requestContext, siteID),
	}); err != nil {
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	wire.WriteStatusOnly(responseWriter, http.StatusNoContent)
}

func (feature *Feature) makeSiteAdministrator(responseWriter http.ResponseWriter, request *http.Request) {
	siteID, userID := web.PathValue(request, "id"), web.PathValue(request, "userId")
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()

	if !feature.maySettleSiteMembership(requestContext, caller.Subject, siteID) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	site, known := feature.directory.SiteByIdentifier(requestContext, siteID)
	if !known {
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	feature.directory.GrantRole(requestContext, userID,
		SiteAdministratorRoleName(valueOrEmpty(site.Name)))

	wire.WriteStatusOnly(responseWriter, http.StatusOK)
}

func (feature *Feature) removeSiteAdministrator(responseWriter http.ResponseWriter, request *http.Request) {
	siteID, userID := web.PathValue(request, "id"), web.PathValue(request, "userId")
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()

	if !feature.maySettleSiteMembership(requestContext, caller.Subject, siteID) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	site, known := feature.directory.SiteByIdentifier(requestContext, siteID)
	if !known {
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	feature.directory.RevokeRole(requestContext, userID,
		SiteAdministratorRoleName(valueOrEmpty(site.Name)))

	wire.WriteStatusOnly(responseWriter, http.StatusNoContent)
}

// maySettleSiteMembership reports whether somebody may change who belongs to a site, and
// who administers it: a global administrator, or an administrator of that site.
func (feature *Feature) maySettleSiteMembership(requestContext context.Context, userID string,
	siteID string) bool {

	return feature.directory.HasGlobalAdministratorRole(requestContext, userID) ||
		feature.directory.IsUserSiteAdministrator(requestContext, userID, siteID)
}

// joinSites adds somebody to each of the sites, stopping at the first that fails. It returns
// that site, and whether every site was joined.
func (feature *Feature) joinSites(requestContext context.Context, userID string, siteIDs []string) (string, bool) {
	for _, siteID := range siteIDs {
		if !feature.directory.AddPersonToSite(requestContext, userID, siteID) {
			return siteID, false
		}
	}
	return "", true
}

// settleSites makes somebody a member of exactly the sites given: it joins the ones they are
// not in, then leaves the ones not listed, recording each change. It stops at the first change
// that fails and returns that site, and whether every change was made.
func (feature *Feature) settleSites(requestContext context.Context, userID string, siteIDs []string) (string, bool) {
	current := map[string]bool{}
	for _, site := range feature.directory.SitesOf(requestContext, userID) {
		current[site.Identifier] = true
	}

	for _, siteID := range siteIDs {
		if current[siteID] {
			continue
		}
		if !feature.directory.AddPersonToSite(requestContext, userID, siteID) {
			return siteID, false
		}
		feature.recordSiteMembership(requestContext, auditlog.ActionUpdate, userID, siteID)
	}

	for siteID := range current {
		if containsText(siteIDs, siteID) {
			continue
		}
		if !feature.directory.RemovePersonFromSite(requestContext, userID, siteID) {
			return siteID, false
		}
		feature.recordSiteMembership(requestContext, auditlog.ActionDelete, userID, siteID)
	}

	return "", true
}

// recordSiteMembership writes the audit entry for somebody joining or leaving a site, in the
// form the membership endpoints write it.
func (feature *Feature) recordSiteMembership(requestContext context.Context, action auditlog.Action,
	userID string, siteID string) {

	details := "Added user " + userID + " to site " + siteID
	if action == auditlog.ActionDelete {
		details = "Deleted user " + userID + " from site " + siteID
	}
	if err := feature.audit.Record(requestContext, auditlog.RecordedAction{
		Kind:       auditlog.KindAdministrator,
		Action:     action,
		EntityType: "SITE-USER",
		EntityID:   siteID,
		Details:    details,
		SiteName:   feature.siteNameOrUnknown(requestContext, siteID),
	}); err != nil {
		feature.logger.Error("recording an audit entry failed",
			slog.String("error.message", err.Error()))
	}
}

func (feature *Feature) siteNameOrUnknown(requestContext context.Context, siteID string) string {
	if site, known := feature.directory.SiteByIdentifier(requestContext, siteID); known {
		if name := valueOrEmpty(site.Name); name != "" {
			return name
		}
	}
	return "Unknown site"
}

func containsText(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
