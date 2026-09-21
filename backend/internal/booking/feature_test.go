package booking_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/booking"
	"github.com/netgroup-polito/prognose/backend/internal/identity"
	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
)

const politoSite = "site-polito"

type storeStub struct {
	bookings   []booking.Booking
	resources  map[int64]booking.BookedResource
	conflicted bool
}

func (stub *storeStub) ListActive(context.Context) ([]booking.Booking, error) {
	return stub.bookings, nil
}

func (stub *storeStub) ListBySites(context.Context, []string) ([]booking.Booking, error) {
	return stub.bookings, nil
}

func (stub *storeStub) ListBySite(context.Context, string) ([]booking.Booking, error) {
	return stub.bookings, nil
}

func (stub *storeStub) ListByResource(context.Context, int64) ([]booking.Booking, error) {
	return stub.bookings, nil
}

func (stub *storeStub) ListByOwner(context.Context, string) ([]booking.Booking, error) {
	return stub.bookings, nil
}

func (stub *storeStub) ListStartingBetween(context.Context, time.Time, time.Time) ([]booking.Booking, error) {
	return stub.bookings, nil
}

func (stub *storeStub) FindByIdentifier(_ context.Context, identifier int64) (booking.Booking, error) {
	for _, found := range stub.bookings {
		if found.Identifier == identifier {
			return found, nil
		}
	}
	return booking.Booking{}, booking.ErrNotFound
}

func (stub *storeStub) FindResource(_ context.Context, resourceID int64) (booking.BookedResource, error) {
	if found, known := stub.resources[resourceID]; known {
		return found, nil
	}
	return booking.BookedResource{}, booking.ErrResourceNotFound
}

func (stub *storeStub) HasConflict(context.Context, int64, time.Time, time.Time, *int64) (bool, error) {
	return stub.conflicted, nil
}

type directoryStub struct {
	globalAdministrator bool
	siteAdministrator   bool
}

func (stub directoryStub) UserName(context.Context, string) string { return "jsmith" }

func (stub directoryStub) UserSiteIDs(context.Context, string) []string { return []string{politoSite} }

func (stub directoryStub) IsUserInSite(_ context.Context, _ string, siteID string) bool {
	return siteID == politoSite
}

func (stub directoryStub) HasGlobalAdministratorRole(context.Context, string) bool {
	return stub.globalAdministrator
}

func (stub directoryStub) IsUserSiteAdministrator(_ context.Context, _ string, siteID string) bool {
	return stub.siteAdministrator && siteID == politoSite
}

func (stub directoryStub) HasRole(context.Context, string, string) bool { return false }

func (stub directoryStub) SiteName(context.Context, string) string { return "polito" }

func (stub directoryStub) Person(_ context.Context, userID string) (identity.Person, bool) {
	if userID == "" {
		return identity.Person{}, false
	}
	return identity.Person{Identifier: userID, Username: textOf("jsmith")}, true
}

func textOf(value string) *string { return &value }

// refusingTransactor stands in for the database in the tests that only read. A test that
// exercises a change provides its own.
type refusingTransactor struct{}

func (refusingTransactor) Within(context.Context, func(booking.Changing) error) error {
	return errors.New("this test does not change anything")
}

func handlerFor(store *storeStub, directory directoryStub) http.Handler {
	discardingLogger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	return web.NewHandler(web.HandlerOptions{
		Logger:   discardingLogger,
		Features: []web.Feature{booking.NewFeature(store, refusingTransactor{}, directory, discardingLogger)},
	})
}

func callAs(t *testing.T, handler http.Handler, path string, userID string) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(http.MethodGet, path, nil)
	request = request.WithContext(auth.NewContextWithIdentity(request.Context(), auth.Identity{Subject: userID}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func storeWithOneBooking() *storeStub {
	return &storeStub{
		bookings: []booking.Booking{{
			Identifier:     1,
			Title:          textOf("Distributed training run"),
			Description:    textOf("on srv-gpu-01"),
			Start:          time.Date(2026, time.September, 17, 9, 0, 0, 0, time.FixedZone("CEST", 2*60*60)),
			End:            time.Date(2026, time.September, 19, 18, 0, 0, 0, time.FixedZone("CEST", 2*60*60)),
			ResourceID:     1,
			ResourceName:   textOf("srv-gpu-01"),
			ResourceSiteID: textOf(politoSite),
			KeycloakID:     textOf("jsmith-id"),
		}},
		resources: map[int64]booking.BookedResource{
			1:  {Identifier: 1, SiteID: textOf(politoSite), Status: textOf("ACTIVE")},
			12: {Identifier: 12, SiteID: textOf(politoSite), Status: textOf("MAINTENANCE")},
		},
	}
}

func TestABookingIsWrittenWithUTCTimestampsAndTheJavaMemberOrder(t *testing.T) {
	recorder := callAs(t, handlerFor(storeWithOneBooking(), directoryStub{}), "/api/events/1", "jsmith-id")

	expected := `{"id":1,"title":"Distributed training run","description":"on srv-gpu-01",` +
		`"start":"2026-09-17T07:00:00.000Z","end":"2026-09-19T16:00:00.000Z","resourceId":1,` +
		`"userId":"jsmith-id","userName":"jsmith","resourceName":"srv-gpu-01"}`

	if recorder.Body.String() != expected {
		t.Fatalf("got  %s\nwant %s", recorder.Body.String(), expected)
	}
}

func TestAFreePeriodReportsDataTrueAndABusyOneDataFalse(t *testing.T) {
	period := "resourceId=1&start=2027-01-05T09:00:00.000Z&end=2027-01-05T10:00:00.000Z"

	free := storeWithOneBooking()
	recorder := callAs(t, handlerFor(free, directoryStub{}), "/api/events/check-conflicts?"+period, "admin")
	expected := `{"success":true,"message":"No conflicts found","data":true}`
	if recorder.Body.String() != expected {
		t.Fatalf("got  %s\nwant %s", recorder.Body.String(), expected)
	}

	busy := storeWithOneBooking()
	busy.conflicted = true
	recorder = callAs(t, handlerFor(busy, directoryStub{}), "/api/events/check-conflicts?"+period, "admin")
	expected = `{"success":true,"message":"The selected time period conflicts with existing bookings","data":false}`
	if recorder.Body.String() != expected {
		t.Fatalf("got  %s\nwant %s", recorder.Body.String(), expected)
	}
}

func TestAvailabilityFollowsTheStateAndTheSite(t *testing.T) {
	store := storeWithOneBooking()

	recorder := callAs(t, handlerFor(store, directoryStub{}), "/api/events/check-resource-availability?resourceId=1", "jsmith-id")
	if recorder.Body.String() != `{"success":true,"message":"Resource is available for booking","data":true}` {
		t.Fatalf("got %s", recorder.Body.String())
	}

	recorder = callAs(t, handlerFor(store, directoryStub{}), "/api/events/check-resource-availability?resourceId=12", "jsmith-id")
	expected := `{"success":true,"message":"Resource is not available for booking. Resource must be in ACTIVE state and you must have access to it.","data":false}`
	if recorder.Body.String() != expected {
		t.Fatalf("got  %s\nwant %s", recorder.Body.String(), expected)
	}
}

func TestAConflictCheckOnAMissingResourceIsAnEnvelopedNotFound(t *testing.T) {
	period := "resourceId=99999&start=2027-01-05T09:00:00.000Z&end=2027-01-05T10:00:00.000Z"

	recorder := callAs(t, handlerFor(storeWithOneBooking(), directoryStub{}),
		"/api/events/check-conflicts?"+period, "admin")

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("got status %d, want 404", recorder.Code)
	}
	if recorder.Body.String() != `{"success":false,"message":"Resource not found"}` {
		t.Fatalf("got %s", recorder.Body.String())
	}
}

func TestSomebodyElsesBookingOutsideMySitesIsForbidden(t *testing.T) {
	store := storeWithOneBooking()
	store.bookings[0].KeycloakID = textOf("somebody-else")
	store.bookings[0].ResourceSiteID = textOf("another-site")

	recorder := callAs(t, handlerFor(store, directoryStub{}), "/api/events/1", "jsmith-id")

	if recorder.Code != http.StatusForbidden || recorder.Body.Len() != 0 {
		t.Fatalf("got status %d with body %q, want an empty 403", recorder.Code, recorder.Body.String())
	}
}

func TestAPeriodThatIsNotAReadableDateFailsTheWaySpringDoes(t *testing.T) {
	recorder := callAs(t, handlerFor(storeWithOneBooking(), directoryStub{}),
		"/api/events?startDate=bogus&endDate=bogus", "admin")

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("got status %d, want 500", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "required type 'java.time.ZonedDateTime'") ||
		!strings.Contains(body, "for value [bogus]") {
		t.Fatalf("got %s", recorder.Body.String())
	}
}
