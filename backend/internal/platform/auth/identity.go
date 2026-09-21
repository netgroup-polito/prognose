package auth

import (
	"context"
	"slices"
	"strings"
)

// GlobalAdministratorRole is the realm role that grants access to everything.
const GlobalAdministratorRole = "global_admin"

const siteAdministratorRoleSuffix = "_site_admin"

type contextKey string

const identityContextKey contextKey = "identity"

// Identity is the authenticated caller, taken from the access token.
type Identity struct {
	Subject  string
	Username string
	Roles    []string
}

// HasRole reports whether the caller carries the given realm role, ignoring case as the
// Java service does when it maps roles into authorities.
func (identity Identity) HasRole(roleName string) bool {
	return slices.ContainsFunc(identity.Roles, func(role string) bool {
		return strings.EqualFold(role, roleName)
	})
}

// IsGlobalAdministrator reports whether the caller may act on every site.
func (identity Identity) IsGlobalAdministrator() bool {
	return identity.HasRole(GlobalAdministratorRole)
}

// AdministeredSiteNames lists the sites the caller administers, derived from the
// <site>_site_admin realm roles, the way KeycloakService.getUserAdminGroups does.
func (identity Identity) AdministeredSiteNames() []string {
	var siteNames []string
	for _, role := range identity.Roles {
		if siteName, found := strings.CutSuffix(role, siteAdministratorRoleSuffix); found {
			siteNames = append(siteNames, siteName)
		}
	}
	return siteNames
}

// NewContextWithIdentity returns a context carrying the authenticated caller.
func NewContextWithIdentity(parent context.Context, identity Identity) context.Context {
	return context.WithValue(parent, identityContextKey, identity)
}

// IdentityFrom returns the authenticated caller, and false on an unauthenticated request.
func IdentityFrom(requestContext context.Context) (Identity, bool) {
	identity, found := requestContext.Value(identityContextKey).(Identity)
	return identity, found
}
