package keycloak

import (
	"context"
	"log/slog"
	"strings"

	"github.com/Nerzal/gocloak/v13"

	"github.com/netgroup-polito/prognose/backend/internal/identity"
)

// AddPerson creates somebody in the realm and returns their new identifier.
func (directory *Directory) AddPerson(callContext context.Context, wanted identity.NewPerson) (string, error) {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return "", err
	}

	enabled := true
	user := gocloak.User{
		Username:      &wanted.Username,
		FirstName:     &wanted.FirstName,
		LastName:      &wanted.LastName,
		Email:         &wanted.Email,
		Enabled:       &enabled,
		EmailVerified: &enabled,
		Attributes:    &map[string][]string{avatarAttribute: {wanted.Avatar}},
	}

	userID, err := directory.client.CreateUser(callContext, token, directory.realm, user)
	if err != nil {
		directory.logger.Error("could not create a user in Keycloak",
			slog.String("error.message", err.Error()))
		return "", err
	}

	directory.forgetAnswers()

	if wanted.Password != "" {
		if err := directory.client.SetPassword(callContext, token, userID, directory.realm,
			wanted.Password, false); err != nil {
			directory.logger.Error("could not set the password of a new user",
				slog.String("error.message", err.Error()))
		}
	}

	for _, role := range wanted.Roles {
		directory.GrantRole(callContext, userID, strings.ToLower(role))
	}

	return userID, nil
}

// ChangePerson writes the parts of somebody the caller asked to change, and reports
// whether it worked, the way the Java service reports a boolean.
func (directory *Directory) ChangePerson(callContext context.Context, userID string,
	changes identity.PersonChanges) bool {

	token, err := directory.tokenFor(callContext)
	if err != nil {
		return false
	}

	existing, err := directory.client.GetUserByID(callContext, token, directory.realm, userID)
	if err != nil {
		directory.logger.Error("could not read the user being changed",
			slog.String("user.id", userID), slog.String("error.message", err.Error()))
		return false
	}

	if changes.Username != nil {
		existing.Username = changes.Username
	}
	if changes.FirstName != nil {
		existing.FirstName = changes.FirstName
	}
	if changes.LastName != nil {
		existing.LastName = changes.LastName
	}
	if changes.Email != nil {
		existing.Email = changes.Email
	}
	if changes.Avatar != nil {
		attributes := map[string][]string{}
		if existing.Attributes != nil {
			attributes = *existing.Attributes
		}
		attributes[avatarAttribute] = []string{*changes.Avatar}
		existing.Attributes = &attributes
	}

	if err := directory.client.UpdateUser(callContext, token, directory.realm, *existing); err != nil {
		directory.logger.Error("could not change a user in Keycloak",
			slog.String("user.id", userID), slog.String("error.message", err.Error()))
		return false
	}

	if changes.Password != nil && *changes.Password != "" {
		if err := directory.client.SetPassword(callContext, token, userID, directory.realm,
			*changes.Password, false); err != nil {
			directory.logger.Error("could not change a password in Keycloak",
				slog.String("user.id", userID), slog.String("error.message", err.Error()))
			return false
		}
	}

	if changes.Roles != nil {
		directory.replaceRoles(callContext, userID, changes.Roles)
	}

	directory.forgetAnswers()
	return true
}

// RemovePerson deletes somebody from the realm.
func (directory *Directory) RemovePerson(callContext context.Context, userID string) error {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return err
	}

	if err := directory.client.DeleteUser(callContext, token, directory.realm, userID); err != nil {
		return err
	}

	directory.forgetAnswers()
	return nil
}

// GrantRole gives somebody a realm role and reports whether it worked. A role the realm
// does not have, or a person who is not there, is a failure rather than an error, which is
// what the Java service reports.
func (directory *Directory) GrantRole(callContext context.Context, userID string, roleName string) bool {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return false
	}

	role, err := directory.client.GetRealmRole(callContext, token, directory.realm, roleName)
	if err != nil || role == nil {
		directory.logger.Warn("the realm has no such role",
			slog.String("role.name", roleName))
		return false
	}

	if err := directory.client.AddRealmRoleToUser(callContext, token, directory.realm, userID,
		[]gocloak.Role{*role}); err != nil {
		directory.logger.Error("could not grant a role",
			slog.String("role.name", roleName), slog.String("user.id", userID),
			slog.String("error.message", err.Error()))
		return false
	}

	directory.forgetAnswers()
	return true
}

// RevokeRole takes a realm role away. A role the realm does not have counts as already
// taken away, which is what the Java service decides.
func (directory *Directory) RevokeRole(callContext context.Context, userID string, roleName string) bool {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return false
	}

	role, err := directory.client.GetRealmRole(callContext, token, directory.realm, roleName)
	if err != nil || role == nil {
		return true
	}

	if err := directory.client.DeleteRealmRoleFromUser(callContext, token, directory.realm, userID,
		[]gocloak.Role{*role}); err != nil {
		directory.logger.Error("could not revoke a role",
			slog.String("role.name", roleName), slog.String("user.id", userID),
			slog.String("error.message", err.Error()))
		return false
	}

	directory.forgetAnswers()
	return true
}

// AddSite creates a site and the realm role that administers it. A site that is not
// private takes in everybody in the realm, which is what the Java service does.
func (directory *Directory) AddSite(callContext context.Context, name string, description string,
	private bool) (string, error) {

	token, err := directory.tokenFor(callContext)
	if err != nil {
		return "", err
	}

	group := gocloak.Group{Name: &name}
	if description != "" {
		group.Attributes = &map[string][]string{"description": {description}}
	}

	siteID, err := directory.client.CreateGroup(callContext, token, directory.realm, group)
	if err != nil {
		directory.logger.Error("could not create a site in Keycloak",
			slog.String("site.name", name), slog.String("error.message", err.Error()))
		return "", err
	}

	directory.forgetAnswers()
	directory.addRole(callContext, identity.SiteAdministratorRoleName(name))

	if !private {
		for _, person := range directory.Everybody(callContext) {
			directory.AddPersonToSite(callContext, person.Identifier, siteID)
		}
	}

	return siteID, nil
}

// RemoveSite deletes a site.
func (directory *Directory) RemoveSite(callContext context.Context, siteID string) bool {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return false
	}

	if err := directory.client.DeleteGroup(callContext, token, directory.realm, siteID); err != nil {
		directory.logger.Error("could not delete a site in Keycloak",
			slog.String("site.id", siteID), slog.String("error.message", err.Error()))
		return false
	}

	directory.forgetAnswers()
	return true
}

// AddPersonToSite puts somebody in a site.
func (directory *Directory) AddPersonToSite(callContext context.Context, userID string, siteID string) bool {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return false
	}

	if err := directory.client.AddUserToGroup(callContext, token, directory.realm, userID, siteID); err != nil {
		directory.logger.Error("could not add somebody to a site",
			slog.String("user.id", userID), slog.String("site.id", siteID),
			slog.String("error.message", err.Error()))
		return false
	}

	directory.forgetAnswers()
	return true
}

// RemovePersonFromSite takes somebody out of a site.
func (directory *Directory) RemovePersonFromSite(callContext context.Context, userID string, siteID string) bool {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return false
	}

	if err := directory.client.DeleteUserFromGroup(callContext, token, directory.realm, userID, siteID); err != nil {
		directory.logger.Error("could not remove somebody from a site",
			slog.String("user.id", userID), slog.String("site.id", siteID),
			slog.String("error.message", err.Error()))
		return false
	}

	directory.forgetAnswers()
	return true
}

// addRole creates a realm role, leaving an existing one alone.
func (directory *Directory) addRole(callContext context.Context, roleName string) {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return
	}

	if existing, err := directory.client.GetRealmRole(callContext, token, directory.realm, roleName); err == nil && existing != nil {
		return
	}

	if _, err := directory.client.CreateRealmRole(callContext, token, directory.realm,
		gocloak.Role{Name: &roleName}); err != nil {
		directory.logger.Error("could not create a realm role",
			slog.String("role.name", roleName), slog.String("error.message", err.Error()))
	}
}

// replaceRoles makes somebody's realm roles the ones asked for, leaving the roles Keycloak
// manages itself alone. The Java service upper-cases the names it is given and then looks
// them up, so the comparison here is case-insensitive too.
func (directory *Directory) replaceRoles(callContext context.Context, userID string, wanted []string) {
	current := directory.UserRealmRoles(callContext, userID)

	keep := map[string]bool{}
	for _, role := range wanted {
		keep[strings.ToLower(role)] = true
	}

	for _, role := range current {
		if !keep[strings.ToLower(role)] && !isManagedByKeycloak(role) {
			directory.RevokeRole(callContext, userID, role)
		}
	}

	for _, role := range wanted {
		directory.GrantRole(callContext, userID, strings.ToLower(role))
	}
}

func isManagedByKeycloak(roleName string) bool {
	return strings.HasPrefix(roleName, "default-roles-") ||
		roleName == "offline_access" || roleName == "uma_authorization"
}

// PersonExists reports whether somebody with this identifier is in the realm.
func (directory *Directory) PersonExists(callContext context.Context, userID string) bool {
	_, known := directory.Person(callContext, userID)
	return known
}

// PersonByUsername finds somebody by the name they sign in with.
func (directory *Directory) PersonByUsername(callContext context.Context, username string) (identity.Person, bool) {
	for _, person := range directory.Everybody(callContext) {
		if person.Username != nil && strings.EqualFold(*person.Username, username) {
			return person, true
		}
	}

	return identity.Person{}, false
}

// PersonByEmail finds somebody by their address.
func (directory *Directory) PersonByEmail(callContext context.Context, email string) (identity.Person, bool) {
	for _, person := range directory.Everybody(callContext) {
		if person.Email != nil && strings.EqualFold(*person.Email, email) {
			return person, true
		}
	}

	return identity.Person{}, false
}

// forgetAnswers throws away the cached answers after a change, so that a read straight
// after a write sees what was written.
func (directory *Directory) forgetAnswers() {
	directory.Forget()
}
