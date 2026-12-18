package identity

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"net/http"
	"strings"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

const customImageRoleName = "custom-iso-uploader"

// The Java methods Spring names when a request arrives without a body at all.
const (
	createUserSignature = "public org.springframework.http.ResponseEntity<java.lang.Object> " +
		"it.polito.cloudresources.be.controller.UserController.createUser(" +
		"it.polito.cloudresources.be.dto.users.CreateUserDTO,org.springframework.security.core.Authentication)"

	updateUserSignature = "public org.springframework.http.ResponseEntity<java.lang.Object> " +
		"it.polito.cloudresources.be.controller.UserController.updateUser(" +
		"java.lang.String,it.polito.cloudresources.be.dto.users.UpdateUserDTO,org.springframework.security.core.Authentication)"

	updateProfileSignature = "public org.springframework.http.ResponseEntity<java.lang.Object> " +
		"it.polito.cloudresources.be.controller.UserController.updateProfile(" +
		"it.polito.cloudresources.be.dto.users.UpdateProfileDTO,org.springframework.security.core.Authentication)"

	addKeySignature = "public org.springframework.http.ResponseEntity<it.polito.cloudresources.be.dto.users.SshKeyDTO> " +
		"it.polito.cloudresources.be.controller.UserController.addWalletKey(" +
		"it.polito.cloudresources.be.dto.users.SshKeyDTO,org.springframework.security.core.Authentication)"

	updateKeySignature = "public org.springframework.http.ResponseEntity<it.polito.cloudresources.be.dto.users.SshKeyDTO> " +
		"it.polito.cloudresources.be.controller.UserController.updateWalletKey(" +
		"java.lang.Long,it.polito.cloudresources.be.dto.users.SshKeyDTO,org.springframework.security.core.Authentication)"

	createSiteSignature = "public org.springframework.http.ResponseEntity<it.polito.cloudresources.be.dto.SiteDTO> " +
		"it.polito.cloudresources.be.controller.SiteController.createSite(" +
		"it.polito.cloudresources.be.dto.SiteDTO,org.springframework.security.core.Authentication,boolean)"
)

func (feature *Feature) createPerson(responseWriter http.ResponseWriter, request *http.Request) {
	var wanted NewPersonRequest
	if err := web.ReadJSONBody(request, &wanted, createUserSignature); err != nil {
		web.WriteUnreadableBodyFailure(responseWriter, err)
		return
	}

	if failures := wanted.Validate(); len(failures) > 0 {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponseWithData(false, "Validation failed", failures))
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()

	if len(feature.directory.AdministeredSiteNames(requestContext, caller.Subject)) == 0 &&
		!feature.directory.HasGlobalAdministratorRole(requestContext, caller.Subject) {
		_ = wire.WriteJSON(responseWriter, http.StatusForbidden,
			wire.NewAPIResponse(false, "User does not have privileges"))
		return
	}

	for _, siteID := range wanted.SiteIDs {
		if _, known := feature.directory.SiteByIdentifier(requestContext, siteID); !known {
			_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
				wire.NewAPIResponseWithData(false, "Validation failed",
					wire.ValidationFailures{"siteIds": "Unknown site: " + siteID}))
			return
		}
		if !feature.maySettleSiteMembership(requestContext, caller.Subject, siteID) {
			_ = wire.WriteJSON(responseWriter, http.StatusForbidden,
				wire.NewAPIResponse(false, "You can only add a new user to sites you administer"))
			return
		}
	}

	if _, taken := feature.directory.PersonByUsername(requestContext, valueOrEmpty(wanted.Username)); taken {
		_ = wire.WriteJSON(responseWriter, http.StatusConflict,
			wire.NewAPIResponse(false, "Username or Email already used"))
		return
	}
	if _, taken := feature.directory.PersonByEmail(requestContext, valueOrEmpty(wanted.Email)); taken {
		_ = wire.WriteJSON(responseWriter, http.StatusConflict,
			wire.NewAPIResponse(false, "Username or Email already used"))
		return
	}

	userID, err := feature.directory.AddPerson(requestContext, NewPerson{
		Username:  valueOrEmpty(wanted.Username),
		FirstName: valueOrEmpty(wanted.FirstName),
		LastName:  valueOrEmpty(wanted.LastName),
		Email:     strings.ToLower(valueOrEmpty(wanted.Email)),
		Avatar:    avatarOrInitials(wanted),
		Password:  valueOrEmpty(wanted.Password),
		Roles:     upperCased(wanted.Roles),
	})
	if err != nil {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponse(false, "Failed to create user: "+err.Error()))
		return
	}

	if failedSiteID, joinedAll := feature.joinSites(requestContext, userID, wanted.SiteIDs); !joinedAll {
		message := "Failed to create user: could not add them to site " + feature.siteNameOrUnknown(requestContext, failedSiteID)
		if err := feature.directory.RemovePerson(requestContext, userID); err != nil {
			feature.logger.Error("could not remove a user whose sites could not be set",
				slog.String("user.id", userID), slog.String("error.message", err.Error()))
			message += ". The user was created anyway and must be removed by hand"
		}
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false, message))
		return
	}

	feature.record(requestContext, auditlog.KindAdministrator, auditlog.ActionCreate, "USER", userID, "")
	for _, siteID := range wanted.SiteIDs {
		feature.recordSiteMembership(requestContext, auditlog.ActionUpdate, userID, siteID)
	}

	created, known := feature.directory.Person(requestContext, userID)
	if !known {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponse(false, "Failed to create user: User created but could not be retrieved"))
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusCreated, describePerson(created))
}

// changePerson updates somebody else. Anybody who administers at least one site may change
// anybody at all, which is what the Java check amounts to: it asks whether the caller
// administers *some* site, not whether they administer one the subject belongs to.
func (feature *Feature) changePerson(responseWriter http.ResponseWriter, request *http.Request) {
	userID := web.PathValue(request, "id")

	var wanted PersonChangesRequest
	if err := web.ReadJSONBody(request, &wanted, updateUserSignature); err != nil {
		web.WriteUnreadableBodyFailure(responseWriter, err)
		return
	}

	if failures := wanted.Validate(); len(failures) > 0 {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponseWithData(false, "Validation failed", failures))
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()

	if userID != caller.Subject &&
		!feature.directory.HasGlobalAdministratorRole(requestContext, caller.Subject) &&
		len(feature.directory.AdministeredSiteNames(requestContext, caller.Subject)) == 0 {
		_ = wire.WriteJSON(responseWriter, http.StatusForbidden,
			wire.NewAPIResponse(false, "User does not have enough privileges"))
		return
	}

	if wanted.SiteIDs != nil {
		if !feature.directory.HasGlobalAdministratorRole(requestContext, caller.Subject) {
			_ = wire.WriteJSON(responseWriter, http.StatusForbidden,
				wire.NewAPIResponse(false, "Only a global administrator can change the sites of a user"))
			return
		}
		for _, siteID := range wanted.SiteIDs {
			if _, known := feature.directory.SiteByIdentifier(requestContext, siteID); !known {
				_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
					wire.NewAPIResponseWithData(false, "Validation failed",
						wire.ValidationFailures{"siteIds": "Unknown site: " + siteID}))
				return
			}
		}
		if failedSiteID, settled := feature.settleSites(requestContext, userID, wanted.SiteIDs); !settled {
			_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError,
				wire.NewAPIResponse(false, "Failed to update user: could not change their membership of site "+
					feature.siteNameOrUnknown(requestContext, failedSiteID)))
			return
		}
	}

	feature.applyPersonChanges(responseWriter, requestContext, userID, wanted,
		auditlog.KindAdministrator, "", "Failed to update user: ")
}

func (feature *Feature) changeMyProfile(responseWriter http.ResponseWriter, request *http.Request) {
	var wanted PersonChangesRequest
	if err := web.ReadJSONBody(request, &wanted, updateProfileSignature); err != nil {
		web.WriteUnreadableBodyFailure(responseWriter, err)
		return
	}

	if failures := wanted.Validate(); len(failures) > 0 {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponseWithData(false, "Validation failed", failures))
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	// The profile payload carries no roles, so a person cannot give themselves one here.
	wanted.Roles = nil

	feature.applyPersonChanges(responseWriter, request.Context(), caller.Subject, wanted,
		auditlog.KindUser, "User profile updated", "Failed to update profile: ")
}

func (feature *Feature) applyPersonChanges(responseWriter http.ResponseWriter,
	requestContext context.Context, userID string, wanted PersonChangesRequest,
	kind auditlog.Kind, details string, failurePrefix string) {

	changed := feature.directory.ChangePerson(requestContext, userID, PersonChanges{
		Username:  wanted.Username,
		FirstName: wanted.FirstName,
		LastName:  wanted.LastName,
		Email:     wanted.Email,
		Avatar:    wanted.Avatar,
		Password:  wanted.Password,
		Roles:     wanted.Roles,
	})
	if !changed {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponse(false, failurePrefix+"Failed to update user in Keycloak"))
		return
	}

	feature.record(requestContext, kind, auditlog.ActionUpdate, "USER", userID, details)

	updated, known := feature.directory.Person(requestContext, userID)
	if !known {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponse(false, failurePrefix+"User updated but could not be retrieved"))
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, describePerson(updated))
}

// removePerson deletes somebody and the bookings they made. Its first check is inverted,
// exactly as the one on /users/by-role is: it refuses the caller when they are not a global
// administrator *and* they administer at least one site, so a site administrator is turned
// away and a plain user is let through. The plain user is then stopped a line later, when
// reading the subject's bookings is refused, which is why the answer names events. It is a
// reproduced defect.
func (feature *Feature) removePerson(responseWriter http.ResponseWriter, request *http.Request) {
	userID := web.PathValue(request, "id")
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()

	if !feature.directory.HasGlobalAdministratorRole(requestContext, caller.Subject) &&
		len(feature.directory.AdministeredSiteNames(requestContext, caller.Subject)) > 0 {
		_ = wire.WriteJSON(responseWriter, http.StatusForbidden,
			wire.NewAPIResponse(false, "User does not have enough privileges"))
		return
	}

	if _, known := feature.directory.Person(requestContext, userID); !known {
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, "User not found"))
		return
	}

	if !feature.mayReadBookingsOf(requestContext, caller.Subject, userID) {
		_ = wire.WriteJSON(responseWriter, http.StatusForbidden,
			wire.NewAPIResponse(false, "You don't have access to this user's events"))
		return
	}

	// One transaction: if Keycloak refuses, the bookings are left as they were.
	if err := feature.contents.RemoveBookingsOf(requestContext, userID, func(forgetContext context.Context) error {
		return feature.directory.RemovePerson(forgetContext, userID)
	}); err != nil {
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError,
			wire.NewAPIResponse(false, "Failed to delete user: "+err.Error()))
		return
	}

	feature.record(requestContext, auditlog.KindAdministrator, auditlog.ActionDelete, "USER", userID,
		"Admin "+caller.Subject+" deleted user: "+describeKeycloakUser(userID))

	_ = wire.WriteJSON(responseWriter, http.StatusOK,
		wire.NewAPIResponse(true, "User deleted successfully"))
}

func (feature *Feature) grantCustomImageRole(responseWriter http.ResponseWriter, request *http.Request) {
	feature.changeCustomImageRole(responseWriter, request, true)
}

func (feature *Feature) revokeCustomImageRole(responseWriter http.ResponseWriter, request *http.Request) {
	feature.changeCustomImageRole(responseWriter, request, false)
}

// changeCustomImageRole grants or revokes the role that allows custom image addresses. A
// failure of any kind — no such role, no such person — is reported with the one message
// the Java service has for it, which does not tell the caller which of them went wrong.
func (feature *Feature) changeCustomImageRole(responseWriter http.ResponseWriter,
	request *http.Request, granting bool) {

	userID := web.PathValue(request, "id")
	caller, _ := auth.IdentityFrom(request.Context())

	if !feature.directory.HasGlobalAdministratorRole(request.Context(), caller.Subject) {
		_ = wire.WriteJSON(responseWriter, http.StatusForbidden,
			wire.NewAPIResponse(false, "Only global admins can manage user roles"))
		return
	}

	verb, worked := "removed", feature.directory.RevokeRole(request.Context(), userID, customImageRoleName)
	if granting {
		verb, worked = "assigned", feature.directory.GrantRole(request.Context(), userID, customImageRoleName)
	}

	if !worked {
		failed := "Failed to remove role"
		if granting {
			failed = "Failed to assign role"
		}
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest, wire.NewAPIResponse(false, failed))
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK,
		wire.NewAPIResponse(true, "Role 'custom-iso-uploader' "+verb+" successfully"))
}

// addMyKey saves a public key. A key saved under a label that is already in use replaces
// the one that was there, rather than being refused or added beside it.
func (feature *Feature) addMyKey(responseWriter http.ResponseWriter, request *http.Request) {
	wanted, readable := readKeyRequest(responseWriter, request, addKeySignature)
	if !readable {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	publicKey := formatKey(valueOrEmpty(wanted.PublicKey))
	if !isAcceptableKey(publicKey) {
		writeRefusal(responseWriter, "SSH key not valid")
		return
	}

	label := valueOrEmpty(wanted.Label)
	if strings.TrimSpace(label) == "" {
		label = feature.generatedKeyLabel()
	}

	var saved Key
	err := feature.changes.Within(request.Context(), func(store KeyRepository) error {
		if existing, err := store.FindKeyByLabel(request.Context(), caller.Subject, label); err == nil {
			saved, err = store.ReplaceKey(request.Context(), existing.Identifier, label,
				publicKey, caller.Subject)
			return err
		}

		added, err := store.AddKey(request.Context(), caller.Subject, label, publicKey, caller.Subject)
		saved = added
		return err
	})
	if err != nil {
		feature.logger.Error("saving a key failed", slog.String("error.message", err.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusCreated, describeKey(saved))
}

func (feature *Feature) changeMyKey(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	wanted, readable := readKeyRequest(responseWriter, request, updateKeySignature)
	if !readable {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	var updated Key
	err := feature.changes.Within(request.Context(), func(store KeyRepository) error {
		existing, ownerID, err := store.FindKey(request.Context(), identifier)
		if err != nil {
			return err
		}

		if ownerID != caller.Subject {
			return errNotYours
		}

		label := valueOrEmpty(existing.Label)
		if wanted.Label != nil && *wanted.Label != "" {
			label = *wanted.Label
		}

		publicKey := valueOrEmpty(existing.PublicKey)
		if wanted.PublicKey != nil && *wanted.PublicKey != "" {
			publicKey = formatKey(*wanted.PublicKey)
			if !isAcceptableKey(publicKey) {
				return errKeyRefused
			}
		}

		updated, err = store.ReplaceKey(request.Context(), identifier, label, publicKey, caller.Subject)
		return err
	})

	switch {
	case errors.Is(err, ErrKeyNotFound):
		writeRefusal(responseWriter, "Ssh Key not found")
	case errors.Is(err, errKeyRefused):
		writeRefusal(responseWriter, "SSH key not valid")
	case errors.Is(err, errNotYours):
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false,
			"An unexpected error occurred: Access denied: You do not own this key"))
	case err != nil:
		feature.logger.Error("updating a key failed", slog.String("error.message", err.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
	default:
		_ = wire.WriteJSON(responseWriter, http.StatusOK, describeKey(updated))
	}
}

func (feature *Feature) removeMyKey(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	var removed bool
	err := feature.changes.Within(request.Context(), func(store KeyRepository) error {
		deleted, err := store.RemoveKey(request.Context(), identifier, caller.Subject)
		removed = deleted
		return err
	})

	switch {
	case err != nil:
		_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError,
			wire.NewAPIResponse(false, "Failed to delete key: "+err.Error()))
	case !removed:
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, "Key not found or access denied"))
	default:
		_ = wire.WriteJSON(responseWriter, http.StatusOK,
			wire.NewAPIResponse(true, "Key deleted successfully"))
	}
}

func readKeyRequest(responseWriter http.ResponseWriter, request *http.Request,
	javaSignature string) (KeyRequest, bool) {

	var wanted KeyRequest

	if err := web.ReadJSONBody(request, &wanted, javaSignature); err != nil {
		web.WriteUnreadableBodyFailure(responseWriter, err)
		return KeyRequest{}, false
	}

	if failures := wanted.Validate(); len(failures) > 0 {
		_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
			wire.NewAPIResponseWithData(false, "Validation failed", failures))
		return KeyRequest{}, false
	}

	return wanted, true
}

// writeRefusal answers an IllegalArgumentException the way the global handler does.
func writeRefusal(responseWriter http.ResponseWriter, reason string) {
	_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
		wire.NewAPIResponse(false, "Input validation failed: "+reason))
}

func (feature *Feature) record(requestContext context.Context, kind auditlog.Kind,
	action auditlog.Action, entityType string, entityID string, details string) {

	if err := feature.audit.Record(requestContext, auditlog.RecordedAction{
		Kind:       kind,
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		Details:    details,
	}); err != nil {
		feature.logger.Error("recording an audit entry failed",
			slog.String("error.message", err.Error()))
	}
}

// mayReadBookingsOf reproduces the rule on /events/my-events: people may read their own,
// a global administrator may read anybody's, and a site administrator may read the bookings
// of somebody who belongs to a site they administer.
func (feature *Feature) mayReadBookingsOf(requestContext context.Context, callerID string,
	subjectID string) bool {

	if callerID == subjectID || feature.directory.HasGlobalAdministratorRole(requestContext, callerID) {
		return true
	}

	administered := feature.directory.AdministeredSiteNames(requestContext, callerID)
	for _, site := range feature.directory.SitesOf(requestContext, subjectID) {
		if containsText(administered, valueOrEmpty(site.Name)) {
			return true
		}
	}

	return false
}

// describeKeycloakUser reproduces what the Java service writes into the audit detail for a
// deleted person: the result of calling toString on a Keycloak UserRepresentation, which
// is the class name and the object's identity hash. The hash is a memory address — it
// differs between two runs of the same service, let alone between two services — so it
// carries no information and cannot be reproduced. The class name and the shape are
// written here, with a value derived from the identifier so that it is at least stable.
func describeKeycloakUser(userID string) string {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(userID))

	return fmt.Sprintf("org.keycloak.representations.idm.UserRepresentation@%x", hash.Sum32())
}

func avatarOrInitials(wanted NewPersonRequest) string {
	if wanted.Avatar != nil && *wanted.Avatar != "" {
		return *wanted.Avatar
	}

	initials := ""
	if wanted.FirstName != nil && *wanted.FirstName != "" {
		initials += strings.ToUpper((*wanted.FirstName)[:1])
	}
	if wanted.LastName != nil && *wanted.LastName != "" {
		initials += strings.ToUpper((*wanted.LastName)[:1])
	}

	return initials
}

func upperCased(roles []string) []string {
	upper := make([]string, 0, len(roles))
	for _, role := range roles {
		upper = append(upper, strings.ToUpper(role))
	}
	return upper
}

var errNotYours = errors.New("the key belongs to somebody else")

var errKeyRefused = errors.New("SSH key not valid")
