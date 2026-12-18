// Package identity serves the endpoints under /users and /sites, which report what
// Keycloak knows: people, the sites they belong to, and the keys they have saved.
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

// Person is somebody Keycloak knows about.
type Person struct {
	Identifier string
	Username   *string
	FirstName  *string
	LastName   *string
	Email      *string
	Avatar     *string
	Roles      []string
}

// Site is a group of people and the resources they may book.
type Site struct {
	Identifier  string
	Name        *string
	Description *string
	MemberCount int
}

// NewPerson is somebody to add to the realm.
type NewPerson struct {
	Username  string
	FirstName string
	LastName  string
	Email     string
	Avatar    string
	Password  string
	Roles     []string
}

// PersonChanges are the parts of somebody the caller asked to change. Only the members
// that are set are written.
type PersonChanges struct {
	Username  *string
	FirstName *string
	LastName  *string
	Email     *string
	Avatar    *string
	Password  *string
	Roles     []string
}

// Directory answers everything these endpoints report, and makes the changes they ask for.
type Directory interface {
	HasGlobalAdministratorRole(callContext context.Context, userID string) bool
	AdministeredSiteNames(callContext context.Context, userID string) []string
	IsUserInSite(callContext context.Context, userID string, siteID string) bool
	IsUserSiteAdministrator(callContext context.Context, userID string, siteID string) bool
	SiteIDByName(callContext context.Context, siteName string) string
	Everybody(callContext context.Context) []Person
	Person(callContext context.Context, userID string) (Person, bool)
	PeopleWithRole(callContext context.Context, roleName string) []Person
	PeopleInSite(callContext context.Context, siteID string) []Person
	SitesOf(callContext context.Context, userID string) []Site
	SiteByIdentifier(callContext context.Context, siteID string) (Site, bool)
	MemberCountOf(callContext context.Context, siteID string) int
	PersonByUsername(callContext context.Context, username string) (Person, bool)
	PersonByEmail(callContext context.Context, email string) (Person, bool)

	AddPerson(callContext context.Context, wanted NewPerson) (string, error)
	ChangePerson(callContext context.Context, userID string, changes PersonChanges) bool
	RemovePerson(callContext context.Context, userID string) error
	GrantRole(callContext context.Context, userID string, roleName string) bool
	RevokeRole(callContext context.Context, userID string, roleName string) bool
	AddSite(callContext context.Context, name string, description string, private bool) (string, error)
	RemoveSite(callContext context.Context, siteID string) bool
	AddPersonToSite(callContext context.Context, userID string, siteID string) bool
	RemovePersonFromSite(callContext context.Context, userID string, siteID string) bool
}

// KeyRepository reads and writes the keys somebody has saved.
type KeyRepository interface {
	KeyReader
	FindKey(queryContext context.Context, identifier int64) (Key, string, error)
	FindKeyByLabel(queryContext context.Context, userID string, label string) (Key, error)
	AddKey(writeContext context.Context, userID string, label string, publicKey string,
		savedBy string) (Key, error)
	ReplaceKey(writeContext context.Context, identifier int64, label string, publicKey string,
		changedBy string) (Key, error)
	RemoveKey(writeContext context.Context, identifier int64, userID string) (bool, error)
}

// KeyTransactor runs one change to the saved keys inside a transaction.
type KeyTransactor interface {
	Within(changeContext context.Context, change func(KeyRepository) error) error
}

// Recorder writes to the audit log.
type Recorder interface {
	Record(writeContext context.Context, action auditlog.RecordedAction) error
}

// SiteContents empties a site of everything the database holds for it, which has to happen
// before Keycloak can forget the group.
type SiteContents interface {
	EmptySite(changeContext context.Context, siteID string, callerID string) error
	RemoveBookingsOf(changeContext context.Context, userID string, forget func(context.Context) error) error
}

// KeyReader reads the keys somebody has saved.
type KeyReader interface {
	ListKeysOf(queryContext context.Context, userID string) ([]Key, error)
}

// PersonResponse is somebody as the API returns them. fullName comes last because Java
// derives it from a getter rather than a field.
type PersonResponse struct {
	Identifier string   `json:"id"`
	Username   *string  `json:"username,omitempty"`
	FirstName  *string  `json:"firstName,omitempty"`
	LastName   *string  `json:"lastName,omitempty"`
	Email      *string  `json:"email,omitempty"`
	Avatar     *string  `json:"avatar,omitempty"`
	Roles      []string `json:"roles,omitempty"`
	SiteID     *string  `json:"siteId,omitempty"`
	FullName   string   `json:"fullName"`
}

// SiteResponse is a site as the API returns it.
type SiteResponse struct {
	Identifier  string   `json:"id"`
	Name        *string  `json:"name,omitempty"`
	Description *string  `json:"description,omitempty"`
	AdminIDs    []string `json:"adminIds,omitempty"`
	AdminNames  []string `json:"adminNames,omitempty"`
	MemberCount int      `json:"memberCount"`
}

// Feature serves the user and site endpoints.
type Feature struct {
	directory Directory
	keys      KeyReader
	changes   KeyTransactor
	audit     Recorder
	contents  SiteContents
	logger    *slog.Logger
}

// FeatureParts are everything the user and site endpoints work with.
type FeatureParts struct {
	Directory Directory
	Keys      KeyReader
	Changes   KeyTransactor
	Audit     Recorder
	Contents  SiteContents
	Logger    *slog.Logger
}

// NewFeature builds the feature from what it reads and what it changes.
func NewFeature(parts FeatureParts) *Feature {
	return &Feature{
		directory: parts.Directory,
		keys:      parts.Keys,
		changes:   parts.Changes,
		audit:     parts.Audit,
		contents:  parts.Contents,
		logger:    parts.Logger,
	}
}

// Register mounts the user and site routes, fixed paths before those with placeholders.
func (feature *Feature) Register(router web.Router) {
	router.Get("/users", feature.listPeople)
	router.Get("/users/me", feature.showMyself)
	router.Get("/users/me/ssh-keys", feature.listMyKeys)
	router.Get("/users/by-role/{role}", feature.listPeopleWithRole)
	router.Get("/users/{id}", feature.showPerson)
	router.Get("/users/{id}/sites", feature.listSitesOfPerson)

	router.Get("/sites", feature.listMySites)
	router.Get("/sites/{id}", feature.showSite)
	router.Get("/sites/{id}/users", feature.listPeopleInSite)
	router.Get("/sites/{id}/admins", feature.listAdministratorsOfSite)

	router.Post("/users", feature.createPerson)
	router.Put("/users/me", feature.changeMyProfile)
	router.Post("/users/me/ssh-keys", feature.addMyKey)
	router.Put("/users/me/ssh-keys/{id}", feature.changeMyKey)
	router.Delete("/users/me/ssh-keys/{id}", feature.removeMyKey)
	router.Put("/users/{id}", feature.changePerson)
	router.Delete("/users/{id}", feature.removePerson)
	router.Put("/users/{id}/roles/custom-iso-uploader", feature.grantCustomImageRole)
	router.Delete("/users/{id}/roles/custom-iso-uploader", feature.revokeCustomImageRole)

	router.Post("/sites", feature.createSite)
	router.Delete("/sites/{id}", feature.removeSite)
	router.Post("/sites/{id}/users/{userId}", feature.addPersonToSite)
	router.Delete("/sites/{id}/users/{userId}", feature.removePersonFromSite)
	router.Post("/sites/{id}/admins/{userId}", feature.makeSiteAdministrator)
	router.Delete("/sites/{id}/admins/{userId}", feature.removeSiteAdministrator)
}

func (feature *Feature) listPeople(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()

	if feature.directory.HasGlobalAdministratorRole(requestContext, caller.Subject) {
		feature.writePeople(responseWriter, feature.directory.Everybody(requestContext))
		return
	}

	administered := feature.directory.AdministeredSiteNames(requestContext, caller.Subject)
	if len(administered) == 0 {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	var people []Person
	for _, siteName := range administered {
		if siteID := feature.directory.SiteIDByName(requestContext, siteName); siteID != "" {
			people = append(people, feature.directory.PeopleInSite(requestContext, siteID)...)
		}
	}

	feature.writePeople(responseWriter, people)
}

func (feature *Feature) showMyself(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	person, known := feature.directory.Person(request.Context(), caller.Subject)
	if !known {
		wire.WriteStatusOnly(responseWriter, http.StatusNotFound)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, describePerson(person))
}

func (feature *Feature) showPerson(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	person, known := feature.directory.Person(request.Context(), web.PathValue(request, "id"))
	if !known {
		// Keycloak refuses an identifier it does not know, the failure reaches the
		// controller's catch-all, and the caller gets a bodiless 500.
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	if !feature.mayReadPeople(request.Context(), caller.Subject) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, describePerson(person))
}

// listSitesOfPerson lists the sites somebody belongs to, for the people allowed to change
// them: a global administrator, or the person themselves reading their own.
func (feature *Feature) listSitesOfPerson(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()
	userID := web.PathValue(request, "id")

	if userID != caller.Subject && !feature.directory.HasGlobalAdministratorRole(requestContext, caller.Subject) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	sites := feature.directory.SitesOf(requestContext, userID)
	responses := make([]SiteResponse, 0, len(sites))
	for _, site := range sites {
		responses = append(responses, describeSite(site))
	}
	_ = wire.WriteJSON(responseWriter, http.StatusOK, responses)
}

// listPeopleWithRole reproduces UserService.getUsersByRole, whose check reads
// "not a global administrator AND administers at least one site" before refusing. The
// condition is inverted: it turns away site administrators and lets everybody else
// through. Reproduced, not corrected.
func (feature *Feature) listPeopleWithRole(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()

	globalAdministrator := feature.directory.HasGlobalAdministratorRole(requestContext, caller.Subject)
	administered := feature.directory.AdministeredSiteNames(requestContext, caller.Subject)

	if !globalAdministrator && len(administered) > 0 {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	feature.writePeople(responseWriter,
		feature.directory.PeopleWithRole(requestContext, web.PathValue(request, "role")))
}

func (feature *Feature) listMySites(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()

	sites := feature.directory.SitesOf(requestContext, caller.Subject)

	responses := make([]SiteResponse, 0, len(sites))
	for _, site := range sites {
		site.MemberCount = feature.directory.MemberCountOf(requestContext, site.Identifier)
		responses = append(responses, describeSite(site))
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, responses)
}

func (feature *Feature) showSite(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()
	siteID := web.PathValue(request, "id")

	if !feature.directory.HasGlobalAdministratorRole(requestContext, caller.Subject) &&
		!feature.directory.IsUserInSite(requestContext, caller.Subject, siteID) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	site, known := feature.directory.SiteByIdentifier(requestContext, siteID)
	if !known {
		wire.WriteStatusOnly(responseWriter, http.StatusNotFound)
		return
	}

	// The Java service counts members only when listing sites, so a single site always
	// reports zero.
	_ = wire.WriteJSON(responseWriter, http.StatusOK, describeSite(site))
}

func (feature *Feature) listPeopleInSite(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()
	siteID := web.PathValue(request, "id")

	if !feature.directory.HasGlobalAdministratorRole(requestContext, caller.Subject) &&
		!feature.directory.IsUserSiteAdministrator(requestContext, caller.Subject, siteID) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	feature.writePeople(responseWriter, feature.directory.PeopleInSite(requestContext, siteID))
}

func (feature *Feature) listAdministratorsOfSite(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())
	requestContext := request.Context()
	siteID := web.PathValue(request, "id")

	if !feature.directory.HasGlobalAdministratorRole(requestContext, caller.Subject) &&
		!feature.directory.IsUserSiteAdministrator(requestContext, caller.Subject, siteID) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	site, known := feature.directory.SiteByIdentifier(requestContext, siteID)
	if !known {
		wire.WriteStatusOnly(responseWriter, http.StatusNotFound)
		return
	}

	administrators := make([]Person, 0)
	for _, person := range feature.directory.PeopleInSite(requestContext, siteID) {
		if feature.directory.IsUserSiteAdministrator(requestContext, person.Identifier, site.Identifier) {
			administrators = append(administrators, person)
		}
	}

	feature.writePeople(responseWriter, administrators)
}

func (feature *Feature) listMyKeys(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	keys, err := feature.keys.ListKeysOf(request.Context(), caller.Subject)
	if err != nil {
		feature.logger.Error("listing keys failed", slog.String("error.message", err.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	responses := make([]KeyResponse, 0, len(keys))
	for _, key := range keys {
		responses = append(responses, describeKey(key))
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, responses)
}

func (feature *Feature) mayReadPeople(requestContext context.Context, userID string) bool {
	return feature.directory.HasGlobalAdministratorRole(requestContext, userID) ||
		len(feature.directory.AdministeredSiteNames(requestContext, userID)) > 0
}

func (feature *Feature) writePeople(responseWriter http.ResponseWriter, people []Person) {
	responses := make([]PersonResponse, 0, len(people))
	for _, person := range people {
		responses = append(responses, describePerson(person))
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, responses)
}

func describePerson(person Person) PersonResponse {
	return PersonResponse{
		Identifier: person.Identifier,
		Username:   person.Username,
		FirstName:  person.FirstName,
		LastName:   person.LastName,
		Email:      person.Email,
		Avatar:     person.Avatar,
		Roles:      person.Roles,
		FullName:   valueOrEmpty(person.FirstName) + " " + valueOrEmpty(person.LastName),
	}
}

func describeSite(site Site) SiteResponse {
	return SiteResponse{
		Identifier:  site.Identifier,
		Name:        site.Name,
		Description: site.Description,
		MemberCount: site.MemberCount,
	}
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
