package auth_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
)

type verifierStub struct {
	identity auth.Identity
	failure  error
}

func (stub verifierStub) Verify(_ *http.Request, _ string) (auth.Identity, error) {
	return stub.identity, stub.failure
}

func handlerUnder(verifier auth.TokenVerifier) http.Handler {
	reachedTheRoute := http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		identity, authenticated := auth.IdentityFrom(request.Context())
		if !authenticated {
			responseWriter.WriteHeader(http.StatusTeapot)
			return
		}
		_, _ = responseWriter.Write([]byte(identity.Subject))
	})

	permitted := []string{"/api/actuator/**", "/api/webhooks/log"}
	return auth.Authenticate(verifier, permitted)(reachedTheRoute)
}

func sendWithAuthorization(t *testing.T, path string, authorization string) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(http.MethodGet, path, nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}

	recorder := httptest.NewRecorder()
	handlerUnder(verifierStub{identity: auth.Identity{Subject: "user-1"}}).ServeHTTP(recorder, request)
	return recorder
}

func TestRequestsWithoutATokenAreRejectedTheWaySpringDoes(t *testing.T) {
	recorder := sendWithAuthorization(t, "/api/events", "")

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("got status %d, want 401", recorder.Code)
	}
	if header := recorder.Header().Get("WWW-Authenticate"); header != "Bearer" {
		t.Fatalf("got WWW-Authenticate %q, want \"Bearer\"", header)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("got body %q, want none", recorder.Body.String())
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "" {
		t.Fatalf("got Content-Type %q, want none", contentType)
	}
}

func TestAnUnknownPathWithoutATokenIsRejectedBeforeRouting(t *testing.T) {
	recorder := sendWithAuthorization(t, "/api/nope", "")

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("got status %d, want 401", recorder.Code)
	}
}

func TestARejectedTokenCarriesTheRecordedDescription(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/events", nil)
	request.Header.Set("Authorization", "Bearer not-a-jwt")

	recorder := httptest.NewRecorder()
	verifier := verifierStub{failure: errors.New("oidc: malformed jwt")}
	handlerUnder(verifier).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("got status %d, want 401", recorder.Code)
	}

	recorded := `Bearer error="invalid_token", error_description="An error occurred while attempting to decode the Jwt: Signed JWT rejected: Invalid signature", error_uri="https://tools.ietf.org/html/rfc6750#section-3.1"`
	if header := recorder.Header().Get("WWW-Authenticate"); header != recorded {
		t.Fatalf("got  %s\nwant %s", header, recorded)
	}
}

func TestPermittedPathsAreServedWithoutAToken(t *testing.T) {
	for _, path := range []string{"/api/actuator/health", "/api/actuator/health/readiness", "/api/webhooks/log"} {
		recorder := sendWithAuthorization(t, path, "")

		if recorder.Code != http.StatusTeapot {
			t.Fatalf("%s: got status %d, want the route to be reached unauthenticated", path, recorder.Code)
		}
	}
}

func TestAValidTokenReachesTheRouteAsTheCaller(t *testing.T) {
	recorder := sendWithAuthorization(t, "/api/events", "Bearer a.valid.token")

	if recorder.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200", recorder.Code)
	}
	if recorder.Body.String() != "user-1" {
		t.Fatalf("got caller %q", recorder.Body.String())
	}
}

func TestSiteRolesAreReadFromTheRealmRoles(t *testing.T) {
	identity := auth.Identity{Roles: []string{"user", "polito_site_admin", "GLOBAL_ADMIN"}}

	if !identity.IsGlobalAdministrator() {
		t.Fatal("a GLOBAL_ADMIN role should grant global administration, whatever its case")
	}

	administered := identity.AdministeredSiteNames()
	if len(administered) != 1 || administered[0] != "polito" {
		t.Fatalf("got administered sites %v, want [polito]", administered)
	}
}
