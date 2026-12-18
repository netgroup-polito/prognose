package identity_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/identity"
	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
)

const (
	globalAdministrator = "admin-id"
	siteAdministrator   = "site-admin-id"
	newPersonID         = "new-person-id"
	politoSite          = "site-polito"
	unimiSite           = "site-unimi"
)

// directoryStub knows two sites and two administrators, and records every change asked of it.
type directoryStub struct {
	failToJoin string
	memberOf   []string

	created []string
	removed []string
	joined  []string
	left    []string
}

func (stub *directoryStub) HasGlobalAdministratorRole(_ context.Context, userID string) bool {
	return userID == globalAdministrator
}

func (stub *directoryStub) AdministeredSiteNames(_ context.Context, userID string) []string {
	if userID == siteAdministrator {
		return []string{"polito"}
	}
	return nil
}

func (stub *directoryStub) IsUserInSite(context.Context, string, string) bool { return false }

func (stub *directoryStub) IsUserSiteAdministrator(_ context.Context, userID string, siteID string) bool {
	return userID == siteAdministrator && siteID == politoSite
}

func (stub *directoryStub) SiteIDByName(context.Context, string) string { return "" }
func (stub *directoryStub) Everybody(context.Context) []identity.Person { return nil }

func (stub *directoryStub) Person(_ context.Context, userID string) (identity.Person, bool) {
	username := "mbarone"
	return identity.Person{Identifier: userID, Username: &username}, true
}

func (stub *directoryStub) PeopleWithRole(context.Context, string) []identity.Person { return nil }
func (stub *directoryStub) PeopleInSite(context.Context, string) []identity.Person   { return nil }
func (stub *directoryStub) SitesOf(context.Context, string) []identity.Site {
	sites := make([]identity.Site, 0, len(stub.memberOf))
	for _, siteID := range stub.memberOf {
		site, _ := stub.SiteByIdentifier(context.Background(), siteID)
		sites = append(sites, site)
	}
	return sites
}

func (stub *directoryStub) SiteByIdentifier(_ context.Context, siteID string) (identity.Site, bool) {
	if siteID != politoSite && siteID != unimiSite {
		return identity.Site{}, false
	}
	name := strings.TrimPrefix(siteID, "site-")
	return identity.Site{Identifier: siteID, Name: &name}, true
}

func (stub *directoryStub) MemberCountOf(context.Context, string) int { return 0 }

func (stub *directoryStub) PersonByUsername(context.Context, string) (identity.Person, bool) {
	return identity.Person{}, false
}

func (stub *directoryStub) PersonByEmail(context.Context, string) (identity.Person, bool) {
	return identity.Person{}, false
}

func (stub *directoryStub) AddPerson(_ context.Context, wanted identity.NewPerson) (string, error) {
	stub.created = append(stub.created, wanted.Username)
	return newPersonID, nil
}

func (stub *directoryStub) ChangePerson(context.Context, string, identity.PersonChanges) bool {
	return true
}

func (stub *directoryStub) RemovePerson(_ context.Context, userID string) error {
	stub.removed = append(stub.removed, userID)
	return nil
}

func (stub *directoryStub) GrantRole(context.Context, string, string) bool  { return true }
func (stub *directoryStub) RevokeRole(context.Context, string, string) bool { return true }

func (stub *directoryStub) AddSite(context.Context, string, string, bool) (string, error) {
	return "", errors.New("this test does not create sites")
}

func (stub *directoryStub) RemoveSite(context.Context, string) bool { return false }

func (stub *directoryStub) AddPersonToSite(_ context.Context, userID string, siteID string) bool {
	if siteID == stub.failToJoin {
		return false
	}
	stub.joined = append(stub.joined, userID+"@"+siteID)
	return true
}

func (stub *directoryStub) RemovePersonFromSite(_ context.Context, userID string, siteID string) bool {
	stub.left = append(stub.left, userID+"@"+siteID)
	return true
}

type recorderStub struct{ entries []auditlog.RecordedAction }

func (stub *recorderStub) Record(_ context.Context, action auditlog.RecordedAction) error {
	stub.entries = append(stub.entries, action)
	return nil
}

func handlerFor(directory *directoryStub, audit *recorderStub) http.Handler {
	quiet := slog.New(slog.NewJSONHandler(io.Discard, nil))
	feature := identity.NewFeature(identity.FeatureParts{Directory: directory, Audit: audit, Logger: quiet})
	return web.NewHandler(web.HandlerOptions{Logger: quiet, Features: []web.Feature{feature}})
}

func call(t *testing.T, handler http.Handler, method string, path string, userID string,
	body string) *httptest.ResponseRecorder {

	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(auth.NewContextWithIdentity(request.Context(), auth.Identity{Subject: userID}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func newPersonBody(siteIDs string) string {
	return `{"username":"mbarone","firstName":"Mirco","lastName":"Barone","email":"mbarone@example.org",` +
		`"password":"a-password","roles":["USER"]` + siteIDs + `}`
}

func TestAGlobalAdministratorCreatesAPersonInTheSitesChosen(t *testing.T) {
	directory, audit := &directoryStub{}, &recorderStub{}

	recorder := call(t, handlerFor(directory, audit), http.MethodPost, "/api/users", globalAdministrator,
		newPersonBody(`,"siteIds":["site-polito","site-unimi"]`))

	if recorder.Code != http.StatusCreated {
		t.Fatalf("got %d: %s", recorder.Code, recorder.Body.String())
	}
	wanted := []string{newPersonID + "@" + politoSite, newPersonID + "@" + unimiSite}
	if !slices.Equal(directory.joined, wanted) {
		t.Errorf("joined %v, want %v", directory.joined, wanted)
	}
	memberships := 0
	for _, entry := range audit.entries {
		if entry.EntityType == "SITE-USER" {
			memberships++
		}
	}
	if memberships != 2 {
		t.Errorf("%d site memberships in the audit log, want 2: %+v", memberships, audit.entries)
	}
}

func TestAPersonCannotBeCreatedInNoSite(t *testing.T) {
	for _, siteIDs := range []string{"", `,"siteIds":[]`} {
		directory := &directoryStub{}

		recorder := call(t, handlerFor(directory, &recorderStub{}), http.MethodPost, "/api/users", globalAdministrator,
			newPersonBody(siteIDs))

		if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "siteIds") {
			t.Errorf("with %q: got %d, want 400 about siteIds: %s", siteIDs, recorder.Code, recorder.Body.String())
		}
		if len(directory.created) != 0 {
			t.Errorf("with %q: created %v in no site", siteIDs, directory.created)
		}
	}
}

func TestASiteAdministratorCreatesAPersonInTheSiteTheyAdminister(t *testing.T) {
	directory := &directoryStub{}

	recorder := call(t, handlerFor(directory, &recorderStub{}), http.MethodPost, "/api/users", siteAdministrator,
		newPersonBody(`,"siteIds":["site-polito"]`))

	if recorder.Code != http.StatusCreated {
		t.Fatalf("got %d: %s", recorder.Code, recorder.Body.String())
	}
	if !slices.Equal(directory.joined, []string{newPersonID + "@" + politoSite}) {
		t.Errorf("joined %v, want the new person in polito", directory.joined)
	}
}

func TestASiteAdministratorCannotPutANewPersonInAnotherSite(t *testing.T) {
	directory := &directoryStub{}

	recorder := call(t, handlerFor(directory, &recorderStub{}), http.MethodPost, "/api/users", siteAdministrator,
		newPersonBody(`,"siteIds":["site-polito","site-unimi"]`))

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 403: %s", recorder.Code, recorder.Body.String())
	}
	if len(directory.created) != 0 || len(directory.joined) != 0 {
		t.Errorf("refused, yet created %v and joined %v", directory.created, directory.joined)
	}
}

func TestAnUnknownSiteIsRefusedBeforeAnybodyIsCreated(t *testing.T) {
	directory := &directoryStub{}

	recorder := call(t, handlerFor(directory, &recorderStub{}), http.MethodPost, "/api/users", globalAdministrator,
		newPersonBody(`,"siteIds":["site-polito","site-nowhere"]`))

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "site-nowhere") {
		t.Fatalf("got %d, want 400 naming the site: %s", recorder.Code, recorder.Body.String())
	}
	if len(directory.created) != 0 {
		t.Errorf("created %v although a site was unknown", directory.created)
	}
}

func TestAPersonWhoCannotJoinASiteIsRemovedAgain(t *testing.T) {
	directory := &directoryStub{failToJoin: unimiSite}

	recorder := call(t, handlerFor(directory, &recorderStub{}), http.MethodPost, "/api/users", globalAdministrator,
		newPersonBody(`,"siteIds":["site-polito","site-unimi"]`))

	if recorder.Code != http.StatusInternalServerError || !strings.Contains(recorder.Body.String(), "unimi") {
		t.Fatalf("got %d, want 500 naming the site: %s", recorder.Code, recorder.Body.String())
	}
	if !slices.Equal(directory.removed, []string{newPersonID}) {
		t.Errorf("removed %v, want the new person removed again", directory.removed)
	}
}

func TestASiteAdministratorChangesTheMembersOfTheirOwnSiteOnly(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodDelete} {
		directory := &directoryStub{}
		handler := handlerFor(directory, &recorderStub{})

		other := "/api/sites/" + unimiSite + "/users/someone-id"
		if recorder := call(t, handler, method, other, siteAdministrator, ""); recorder.Code != http.StatusForbidden {
			t.Errorf("%s on a site they do not administer: got %d, want 403", method, recorder.Code)
		}
		if len(directory.joined)+len(directory.left) != 0 {
			t.Errorf("%s refused, yet changed a site: joined %v, left %v", method, directory.joined, directory.left)
		}

		own := "/api/sites/" + politoSite + "/users/someone-id"
		if recorder := call(t, handler, method, own, siteAdministrator, ""); recorder.Code >= 300 {
			t.Errorf("%s on their own site: got %d", method, recorder.Code)
		}
		if recorder := call(t, handler, method, other, globalAdministrator, ""); recorder.Code >= 300 {
			t.Errorf("%s by a global administrator: got %d", method, recorder.Code)
		}
	}
}

func TestAGlobalAdministratorMovesAPersonBetweenSites(t *testing.T) {
	directory := &directoryStub{memberOf: []string{politoSite}}

	recorder := call(t, handlerFor(directory, &recorderStub{}), http.MethodPut, "/api/users/someone-id", globalAdministrator,
		`{"firstName":"Mirco","siteIds":["site-unimi"]}`)

	if recorder.Code != http.StatusOK {
		t.Fatalf("got %d: %s", recorder.Code, recorder.Body.String())
	}
	if !slices.Equal(directory.joined, []string{"someone-id@" + unimiSite}) ||
		!slices.Equal(directory.left, []string{"someone-id@" + politoSite}) {
		t.Errorf("joined %v and left %v, want to join unimi and leave polito", directory.joined, directory.left)
	}
}

func TestAnEditWithoutSitesLeavesMembershipAlone(t *testing.T) {
	directory := &directoryStub{memberOf: []string{politoSite}}

	recorder := call(t, handlerFor(directory, &recorderStub{}), http.MethodPut, "/api/users/someone-id", siteAdministrator,
		`{"firstName":"Mirco"}`)

	if recorder.Code != http.StatusOK {
		t.Fatalf("a site administrator could no longer edit a person: %d %s", recorder.Code, recorder.Body.String())
	}
	if len(directory.joined)+len(directory.left) != 0 {
		t.Errorf("joined %v and left %v without being asked", directory.joined, directory.left)
	}
}

func TestOnlyAGlobalAdministratorChangesTheSitesOfAPersonOnEdit(t *testing.T) {
	directory := &directoryStub{memberOf: []string{politoSite}}

	recorder := call(t, handlerFor(directory, &recorderStub{}), http.MethodPut, "/api/users/someone-id", siteAdministrator,
		`{"siteIds":["site-polito","site-unimi"]}`)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 403: %s", recorder.Code, recorder.Body.String())
	}
	if len(directory.joined)+len(directory.left) != 0 {
		t.Errorf("refused, yet joined %v and left %v", directory.joined, directory.left)
	}
}

func TestAnEditCannotLeaveAPersonInNoSite(t *testing.T) {
	directory := &directoryStub{memberOf: []string{politoSite}}

	recorder := call(t, handlerFor(directory, &recorderStub{}), http.MethodPut, "/api/users/someone-id", globalAdministrator,
		`{"siteIds":[]}`)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400: %s", recorder.Code, recorder.Body.String())
	}
	if len(directory.left) != 0 {
		t.Errorf("left %v although the request was refused", directory.left)
	}
}

func TestTheSitesOfAPersonAreReadByAGlobalAdministratorOrThemselves(t *testing.T) {
	handler := handlerFor(&directoryStub{memberOf: []string{politoSite}}, &recorderStub{})

	recorder := call(t, handler, http.MethodGet, "/api/users/someone-id/sites", globalAdministrator, "")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"id":"site-polito"`) {
		t.Errorf("global administrator: got %d %s", recorder.Code, recorder.Body.String())
	}
	if recorder := call(t, handler, http.MethodGet, "/api/users/someone-id/sites", "someone-id", ""); recorder.Code != http.StatusOK {
		t.Errorf("the person themselves: got %d", recorder.Code)
	}
	if recorder := call(t, handler, http.MethodGet, "/api/users/someone-id/sites", siteAdministrator, ""); recorder.Code != http.StatusForbidden {
		t.Errorf("a site administrator reading somebody else: got %d, want 403", recorder.Code)
	}
}
