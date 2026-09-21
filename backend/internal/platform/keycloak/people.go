package keycloak

import (
	"context"
	"log/slog"

	"github.com/Nerzal/gocloak/v13"

	"github.com/netgroup-polito/prognose/backend/internal/identity"
)

const avatarAttribute = "avatar"

// Everybody lists the people the realm knows about.
func (directory *Directory) Everybody(callContext context.Context) []identity.Person {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return nil
	}

	users, err := directory.client.GetUsers(callContext, token, directory.realm, gocloak.GetUsersParams{})
	if err != nil {
		directory.logger.Error("could not read the users from Keycloak",
			slog.String("error.message", err.Error()))
		return nil
	}

	return directory.describeAll(callContext, users)
}

// Person returns somebody by identifier.
func (directory *Directory) Person(callContext context.Context, userID string) (identity.Person, bool) {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return identity.Person{}, false
	}

	user, err := directory.client.GetUserByID(callContext, token, directory.realm, userID)
	if err != nil || user == nil {
		return identity.Person{}, false
	}

	return directory.describe(callContext, user), true
}

// PeopleWithRole lists the people who hold a realm role.
func (directory *Directory) PeopleWithRole(callContext context.Context, roleName string) []identity.Person {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return nil
	}

	users, err := directory.client.GetUsersByRoleName(callContext, token, directory.realm, roleName,
		gocloak.GetUsersByRoleParams{})
	if err != nil {
		directory.logger.Error("could not read the users of a role from Keycloak",
			slog.String("role.name", roleName), slog.String("error.message", err.Error()))
		return nil
	}

	return directory.describeAll(callContext, users)
}

// UserIDsWithRole lists the Keycloak identifiers of the people who hold a realm role.
func (directory *Directory) UserIDsWithRole(callContext context.Context, roleName string) []string {
	people := directory.PeopleWithRole(callContext, roleName)

	userIDs := make([]string, 0, len(people))
	for _, person := range people {
		userIDs = append(userIDs, person.Identifier)
	}

	return userIDs
}

// PeopleInSite lists the members of a site.
func (directory *Directory) PeopleInSite(callContext context.Context, siteID string) []identity.Person {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return nil
	}

	users, err := directory.client.GetGroupMembers(callContext, token, directory.realm, siteID,
		gocloak.GetGroupsParams{})
	if err != nil {
		directory.logger.Error("could not read the members of a site from Keycloak",
			slog.String("site.id", siteID), slog.String("error.message", err.Error()))
		return nil
	}

	return directory.describeAll(callContext, users)
}

// SitesOf lists the sites somebody belongs to.
func (directory *Directory) SitesOf(callContext context.Context, userID string) []identity.Site {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return nil
	}

	groups, err := directory.client.GetUserGroups(callContext, token, directory.realm, userID,
		gocloak.GetGroupsParams{})
	if err != nil {
		directory.logger.Error("could not read the sites of a user from Keycloak",
			slog.String("user.id", userID), slog.String("error.message", err.Error()))
		return nil
	}

	sites := make([]identity.Site, 0, len(groups))
	for _, group := range groups {
		if group != nil && group.ID != nil {
			sites = append(sites, describeSite(group))
		}
	}

	return sites
}

// SiteByIdentifier returns one site.
func (directory *Directory) SiteByIdentifier(callContext context.Context, siteID string) (identity.Site, bool) {
	token, err := directory.tokenFor(callContext)
	if err != nil {
		return identity.Site{}, false
	}

	group, err := directory.client.GetGroup(callContext, token, directory.realm, siteID)
	if err != nil || group == nil || group.ID == nil {
		return identity.Site{}, false
	}

	return describeSite(group), true
}

func describeSite(group *gocloak.Group) identity.Site {
	site := identity.Site{Name: group.Name}
	if group.ID != nil {
		site.Identifier = *group.ID
	}

	if group.Attributes != nil {
		if values, present := (*group.Attributes)["description"]; present && len(values) > 0 {
			description := values[0]
			site.Description = &description
		}
	}

	return site
}

// MemberCountOf returns how many people belong to a site.
func (directory *Directory) MemberCountOf(callContext context.Context, siteID string) int {
	return len(directory.PeopleInSite(callContext, siteID))
}

func (directory *Directory) describeAll(callContext context.Context, users []*gocloak.User) []identity.Person {
	people := make([]identity.Person, 0, len(users))
	for _, user := range users {
		if user != nil {
			people = append(people, directory.describe(callContext, user))
		}
	}
	return people
}

func (directory *Directory) describe(callContext context.Context, user *gocloak.User) identity.Person {
	person := identity.Person{
		Username:  user.Username,
		FirstName: user.FirstName,
		LastName:  user.LastName,
		Email:     user.Email,
	}

	if user.ID != nil {
		person.Identifier = *user.ID
		person.Roles = directory.UserRealmRoles(callContext, *user.ID)
	}

	if user.Attributes != nil {
		if values, present := (*user.Attributes)[avatarAttribute]; present && len(values) > 0 {
			avatar := values[0]
			person.Avatar = &avatar
		}
	}

	return person
}
