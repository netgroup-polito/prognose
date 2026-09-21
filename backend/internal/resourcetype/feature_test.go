package resourcetype_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/resourcetype"
)

const (
	politoSite = "site-polito"
	otherSite  = "site-other"
)

type storeStub struct {
	bySite       map[string][]resourcetype.ResourceType
	all          []resourcetype.ResourceType
	listAllCalls int
}

func (stub *storeStub) ListAll(context.Context) ([]resourcetype.ResourceType, error) {
	stub.listAllCalls++
	return stub.all, nil
}

func (stub *storeStub) ListBySite(_ context.Context, siteID string) ([]resourcetype.ResourceType, error) {
	return stub.bySite[siteID], nil
}

func (stub *storeStub) ListBySites(_ context.Context, siteIDs []string) ([]resourcetype.ResourceType, error) {
	var found []resourcetype.ResourceType
	for _, siteID := range siteIDs {
		found = append(found, stub.bySite[siteID]...)
	}
	return found, nil
}

func (stub *storeStub) FindByIdentifier(_ context.Context, identifier int64) (resourcetype.ResourceType, error) {
	for _, resourceType := range stub.all {
		if resourceType.Identifier == identifier {
			return resourceType, nil
		}
	}
	return resourcetype.ResourceType{}, resourcetype.ErrNotFound
}

type directoryStub struct {
	sitesOfUser         map[string][]string
	globalAdministrator map[string]bool
	siteAdministrator   map[string]bool
}

func (stub directoryStub) SiteName(_ context.Context, siteID string) string {
	return map[string]string{politoSite: "polito", otherSite: "other"}[siteID]
}

func (stub directoryStub) UserSiteIDs(_ context.Context, userID string) []string {
	return stub.sitesOfUser[userID]
}

func (stub directoryStub) IsUserInSite(_ context.Context, userID string, siteID string) bool {
	for _, belongsTo := range stub.sitesOfUser[userID] {
		if belongsTo == siteID {
			return true
		}
	}
	return false
}

func (stub directoryStub) IsUserSiteAdministrator(_ context.Context, userID string, _ string) bool {
	return stub.siteAdministrator[userID]
}

// refusingTransactor stands in for the database in the tests that only read.
type refusingTransactor struct{}

func (refusingTransactor) Within(context.Context, func(resourcetype.Changing) error) error {
	return errors.New("this test does not change anything")
}

func (stub directoryStub) HasGlobalAdministratorRole(_ context.Context, userID string) bool {
	return stub.globalAdministrator[userID]
}

func textOf(value string) *string { return &value }

func newFeatureUnderTest() (*storeStub, http.Handler) {
	server := resourcetype.ResourceType{
		Identifier: 1, Name: textOf("Server"), Colour: textOf("#1976d2"), SiteID: textOf(politoSite),
	}
	storage := resourcetype.ResourceType{
		Identifier: 2, Name: textOf("Storage"), Colour: textOf("#D81B60"), SiteID: textOf(otherSite),
	}

	store := &storeStub{
		all:    []resourcetype.ResourceType{server, storage},
		bySite: map[string][]resourcetype.ResourceType{politoSite: {server}, otherSite: {storage}},
	}
	directory := directoryStub{
		sitesOfUser:         map[string][]string{"admin": {politoSite}, "jsmith": {politoSite}},
		globalAdministrator: map[string]bool{"admin": true},
	}

	feature := resourcetype.NewFeature(store, refusingTransactor{}, directory,
		slog.New(slog.NewJSONHandler(io.Discard, nil)))
	handler := web.NewHandler(web.HandlerOptions{
		Logger:   slog.New(slog.NewJSONHandler(io.Discard, nil)),
		Features: []web.Feature{feature},
	})

	return store, handler
}

func callAs(t *testing.T, handler http.Handler, path string, userID string) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(http.MethodGet, path, nil)
	request = request.WithContext(auth.NewContextWithIdentity(request.Context(), auth.Identity{Subject: userID}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestListingReturnsTheSitesOfTheCaller(t *testing.T) {
	_, handler := newFeatureUnderTest()

	recorder := callAs(t, handler, "/api/resource-types", "jsmith")

	expected := `[{"id":1,"name":"Server","color":"#1976d2","siteId":"site-polito","siteName":"polito"}]`
	if recorder.Body.String() != expected {
		t.Fatalf("got  %s\nwant %s", recorder.Body.String(), expected)
	}
}

func TestAGlobalAdministratorStillOnlySeesTheirOwnSites(t *testing.T) {
	store, handler := newFeatureUnderTest()

	recorder := callAs(t, handler, "/api/resource-types", "admin")

	expected := `[{"id":1,"name":"Server","color":"#1976d2","siteId":"site-polito","siteName":"polito"}]`
	if recorder.Body.String() != expected {
		t.Fatalf("got  %s\nwant %s\n\nThe Java service reads every resource type for a global "+
			"administrator and then discards the result, so the answer is the caller's own sites. "+
			"This test fails if that defect is quietly fixed while porting.",
			recorder.Body.String(), expected)
	}
	if store.listAllCalls != 1 {
		t.Fatalf("the discarded read of every resource type happened %d times, want 1", store.listAllCalls)
	}
}

func TestAskingForASiteTheCallerIsNotInIsForbiddenWithNoBody(t *testing.T) {
	_, handler := newFeatureUnderTest()

	recorder := callAs(t, handler, "/api/resource-types?siteId="+otherSite, "jsmith")

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("got status %d, want 403", recorder.Code)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("got body %q, want none", recorder.Body.String())
	}
}

func TestAGlobalAdministratorMayAskForAnySite(t *testing.T) {
	_, handler := newFeatureUnderTest()

	recorder := callAs(t, handler, "/api/resource-types?siteId="+otherSite, "admin")

	expected := `[{"id":2,"name":"Storage","color":"#D81B60","siteId":"site-other","siteName":"other"}]`
	if recorder.Body.String() != expected {
		t.Fatalf("got  %s\nwant %s", recorder.Body.String(), expected)
	}
}

func TestAMissingResourceTypeIsAnEmptyNotFound(t *testing.T) {
	_, handler := newFeatureUnderTest()

	recorder := callAs(t, handler, "/api/resource-types/404", "admin")

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("got status %d, want 404", recorder.Code)
	}
	if recorder.Body.Len() != 0 || recorder.Header().Get("Content-Type") != "" {
		t.Fatalf("got body %q and Content-Type %q, want neither",
			recorder.Body.String(), recorder.Header().Get("Content-Type"))
	}
}

func TestAnIdentifierThatIsNotANumberFailsTheWaySpringDoes(t *testing.T) {
	_, handler := newFeatureUnderTest()

	recorder := callAs(t, handler, "/api/resource-types/abc", "admin")

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("got status %d, want 500", recorder.Code)
	}

	recorded := `{"success":false,"message":"An unexpected error occurred: Failed to convert value of type 'java.lang.String' to required type 'java.lang.Long'; For input string: \"abc\""}`
	if recorder.Body.String() != recorded {
		t.Fatalf("got  %s\nwant %s", recorder.Body.String(), recorded)
	}
}
