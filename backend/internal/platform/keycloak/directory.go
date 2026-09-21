package keycloak

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Nerzal/gocloak/v13"
)

// GlobalAdministratorRole is the realm role that grants access to every site.
const GlobalAdministratorRole = "global_admin"

const (
	answerLifetime          = time.Minute
	tokenRefreshLeadTime    = 30 * time.Second
	defaultRequestTimeLimit = 10 * time.Second
)

// Directory answers the questions the service asks about people and sites: which sites
// somebody belongs to, which realm roles they hold, and what a site is called. A site is
// a Keycloak group, and its identifier is the group's own identifier.
//
// Every answer is cached briefly, as the Java service caches its equivalents, and every
// failure is reported as "no" rather than as an error, which is also what the Java
// service does: it logs and returns an empty result.
type Directory struct {
	client       *gocloak.GoCloak
	realm        string
	clientID     string
	clientSecret string
	logger       *slog.Logger

	tokenGuard     sync.Mutex
	accessToken    string
	tokenExpiresAt time.Time

	answers *answerCache
}

// NewDirectory builds a directory that reaches Keycloak with the service account of the
// configured client, the way the Java backend's admin client does.
func NewDirectory(authServerURL string, realm string, clientID string, clientSecret string, logger *slog.Logger) *Directory {
	return &Directory{
		client:       gocloak.NewClient(authServerURL),
		realm:        realm,
		clientID:     clientID,
		clientSecret: clientSecret,
		logger:       logger,
		answers:      newAnswerCache(answerLifetime),
	}
}

// SiteName returns the name of a site, or an empty string when it cannot be read.
func (directory *Directory) SiteName(callContext context.Context, siteID string) string {
	if siteID == "" {
		return ""
	}

	return cachedAnswer(directory.answers, "siteName:"+siteID, func() string {
		token, err := directory.tokenFor(callContext)
		if err != nil {
			return ""
		}

		group, err := directory.client.GetGroup(callContext, token, directory.realm, siteID)
		if err != nil {
			directory.logger.Error("could not read the site from Keycloak",
				slog.String("site.id", siteID), slog.String("error.message", err.Error()))
			return ""
		}
		if group == nil || group.Name == nil {
			return ""
		}

		return *group.Name
	})
}

// UserName returns somebody's login name, or an empty string when it cannot be read. The
// Java mapper looks this up for every booking it returns, so the answer is cached.
func (directory *Directory) UserName(callContext context.Context, userID string) string {
	if userID == "" {
		return ""
	}

	return cachedAnswer(directory.answers, "userName:"+userID, func() string {
		token, err := directory.tokenFor(callContext)
		if err != nil {
			return ""
		}

		user, err := directory.client.GetUserByID(callContext, token, directory.realm, userID)
		if err != nil {
			directory.logger.Error("could not read a user from Keycloak",
				slog.String("user.id", userID), slog.String("error.message", err.Error()))
			return ""
		}
		if user == nil || user.Username == nil {
			return ""
		}

		return *user.Username
	})
}

// UserSiteIDs lists the sites somebody belongs to.
func (directory *Directory) UserSiteIDs(callContext context.Context, userID string) []string {
	return cachedAnswer(directory.answers, "userSites:"+userID, func() []string {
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

		siteIDs := make([]string, 0, len(groups))
		for _, group := range groups {
			if group != nil && group.ID != nil {
				siteIDs = append(siteIDs, *group.ID)
			}
		}
		return siteIDs
	})
}

// UserRealmRoles lists the realm roles somebody holds.
func (directory *Directory) UserRealmRoles(callContext context.Context, userID string) []string {
	return cachedAnswer(directory.answers, "userRoles:"+userID, func() []string {
		token, err := directory.tokenFor(callContext)
		if err != nil {
			return nil
		}

		roles, err := directory.client.GetRealmRolesByUserID(callContext, token, directory.realm, userID)
		if err != nil {
			directory.logger.Error("could not read the roles of a user from Keycloak",
				slog.String("user.id", userID), slog.String("error.message", err.Error()))
			return nil
		}

		roleNames := make([]string, 0, len(roles))
		for _, role := range roles {
			if role != nil && role.Name != nil {
				roleNames = append(roleNames, *role.Name)
			}
		}
		return roleNames
	})
}

// AdministeredSiteNames lists the sites somebody administers, taken from the
// <site>_site_admin realm roles, as KeycloakService.getUserAdminGroups does.
func (directory *Directory) AdministeredSiteNames(callContext context.Context, userID string) []string {
	var siteNames []string

	for _, role := range directory.UserRealmRoles(callContext, userID) {
		if siteName, found := strings.CutSuffix(role, "_site_admin"); found {
			siteNames = append(siteNames, siteName)
		}
	}

	return siteNames
}

// AdministeredSiteIDs lists the identifiers of the sites somebody administers. The Java
// service reaches them by name first and then looks each name up as a group, so a site
// whose group has been removed drops out.
func (directory *Directory) AdministeredSiteIDs(callContext context.Context, userID string) []string {
	var siteIDs []string

	for _, siteName := range directory.AdministeredSiteNames(callContext, userID) {
		if siteID := directory.SiteIDByName(callContext, siteName); siteID != "" {
			siteIDs = append(siteIDs, siteID)
		}
	}

	return siteIDs
}

// SiteIDByName returns the identifier of the site with the given name, or an empty string.
func (directory *Directory) SiteIDByName(callContext context.Context, siteName string) string {
	return cachedAnswer(directory.answers, "siteByName:"+siteName, func() string {
		token, err := directory.tokenFor(callContext)
		if err != nil {
			return ""
		}

		groups, err := directory.client.GetGroups(callContext, token, directory.realm, gocloak.GetGroupsParams{})
		if err != nil {
			directory.logger.Error("could not read the sites from Keycloak",
				slog.String("error.message", err.Error()))
			return ""
		}

		for _, group := range groups {
			if group != nil && group.Name != nil && *group.Name == siteName && group.ID != nil {
				return *group.ID
			}
		}

		return ""
	})
}

// IsUserSiteAdministrator reports whether somebody administers a site, named here by its
// identifier.
func (directory *Directory) IsUserSiteAdministrator(callContext context.Context, userID string, siteID string) bool {
	if directory.HasGlobalAdministratorRole(callContext, userID) {
		return true
	}

	for _, administered := range directory.AdministeredSiteIDs(callContext, userID) {
		if administered == siteID {
			return true
		}
	}

	return false
}

// IsUserInSite reports whether somebody belongs to a site.
func (directory *Directory) IsUserInSite(callContext context.Context, userID string, siteID string) bool {
	for _, belongsTo := range directory.UserSiteIDs(callContext, userID) {
		if belongsTo == siteID {
			return true
		}
	}
	return false
}

// HasGlobalAdministratorRole reports whether somebody may act on every site. The role is
// read from Keycloak rather than from the access token, because the Java service reads it
// from Keycloak too: a role granted after a token was issued takes effect immediately.
func (directory *Directory) HasGlobalAdministratorRole(callContext context.Context, userID string) bool {
	return directory.HasRole(callContext, userID, GlobalAdministratorRole)
}

// HasRole reports whether somebody holds a realm role, ignoring case as the Java service does.
func (directory *Directory) HasRole(callContext context.Context, userID string, roleName string) bool {
	for _, role := range directory.UserRealmRoles(callContext, userID) {
		if strings.EqualFold(role, roleName) {
			return true
		}
	}
	return false
}

// IsReachable reports whether Keycloak answers, for the readiness probe.
func (directory *Directory) IsReachable(callContext context.Context) error {
	checkContext, cancelCheck := context.WithTimeout(callContext, defaultRequestTimeLimit)
	defer cancelCheck()

	_, err := directory.tokenFor(checkContext)
	return err
}

func (directory *Directory) tokenFor(callContext context.Context) (string, error) {
	directory.tokenGuard.Lock()
	defer directory.tokenGuard.Unlock()

	if directory.accessToken != "" && time.Now().Before(directory.tokenExpiresAt.Add(-tokenRefreshLeadTime)) {
		return directory.accessToken, nil
	}

	token, err := directory.client.LoginClient(callContext, directory.clientID, directory.clientSecret, directory.realm)
	if err != nil {
		directory.logger.Error("could not authenticate against Keycloak",
			slog.String("error.message", err.Error()))
		return "", err
	}

	directory.accessToken = token.AccessToken
	directory.tokenExpiresAt = time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)
	return directory.accessToken, nil
}
