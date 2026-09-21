package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The expected values were read from the running Java service on 2026-09-21, not inferred
// from its configuration, because Spring's answer is narrower than what it is configured to
// allow: it echoes back the headers the browser asked for rather than the full allowed list.

var frontendOrigins = []string{"http://localhost:23000", "http://localhost:3000"}

func reachedTheRoute() (http.Handler, *bool) {
	arrived := false
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		arrived = true
		writer.WriteHeader(http.StatusTeapot)
	}), &arrived
}

func TestPreflightIsAnsweredWithoutReachingTheRoute(t *testing.T) {
	route, arrived := reachedTheRoute()
	request := httptest.NewRequest(http.MethodOptions, "/api/resources", nil)
	request.Header.Set("Origin", "http://localhost:23000")
	request.Header.Set("Access-Control-Request-Method", "GET")
	request.Header.Set("Access-Control-Request-Headers", "authorization")
	recorder := httptest.NewRecorder()

	allowCrossOrigin(frontendOrigins)(route).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("answered %d, want 200: a browser sends this one unauthenticated", recorder.Code)
	}
	if *arrived {
		t.Error("the preflight reached the route; it should be answered before authentication")
	}

	for header, want := range map[string]string{
		"Access-Control-Allow-Origin":      "http://localhost:23000",
		"Access-Control-Allow-Methods":     "GET,POST,PUT,DELETE,OPTIONS,PATCH",
		"Access-Control-Allow-Headers":     "authorization",
		"Access-Control-Allow-Credentials": "true",
		"Access-Control-Max-Age":           "3600",
	} {
		if got := recorder.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}

func TestPreflightEchoesOnlyTheHeadersThatWereAskedFor(t *testing.T) {
	route, _ := reachedTheRoute()
	request := httptest.NewRequest(http.MethodOptions, "/api/events", nil)
	request.Header.Set("Origin", "http://localhost:3000")
	request.Header.Set("Access-Control-Request-Method", "POST")
	request.Header.Set("Access-Control-Request-Headers", "content-type")
	recorder := httptest.NewRecorder()

	allowCrossOrigin(frontendOrigins)(route).ServeHTTP(recorder, request)

	if got := recorder.Header().Get("Access-Control-Allow-Headers"); got != "content-type" {
		t.Errorf("Access-Control-Allow-Headers = %q, want %q", got, "content-type")
	}
}

func TestAnUnknownOriginIsRefused(t *testing.T) {
	route, arrived := reachedTheRoute()
	request := httptest.NewRequest(http.MethodOptions, "/api/resources", nil)
	request.Header.Set("Origin", "http://somewhere.else")
	request.Header.Set("Access-Control-Request-Method", "GET")
	recorder := httptest.NewRecorder()

	allowCrossOrigin(frontendOrigins)(route).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Errorf("answered %d, want 403", recorder.Code)
	}
	if body := recorder.Body.String(); body != "Invalid CORS request" {
		t.Errorf("body = %q, want %q", body, "Invalid CORS request")
	}
	if recorder.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("a refused origin was told it is allowed")
	}
	if *arrived {
		t.Error("a refused preflight reached the route")
	}
}

func TestAnOrdinaryCrossOriginRequestIsAnsweredByTheRoute(t *testing.T) {
	route, arrived := reachedTheRoute()
	request := httptest.NewRequest(http.MethodGet, "/api/resources", nil)
	request.Header.Set("Origin", "http://localhost:23000")
	recorder := httptest.NewRecorder()

	allowCrossOrigin(frontendOrigins)(route).ServeHTTP(recorder, request)

	if !*arrived {
		t.Fatal("the request never reached the route")
	}
	if recorder.Code != http.StatusTeapot {
		t.Errorf("answered %d, want the route's own 418", recorder.Code)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:23000" {
		t.Errorf("Access-Control-Allow-Origin = %q, want the caller's origin", got)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Access-Control-Allow-Credentials = %q, want true", got)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Methods"); got != "" {
		t.Errorf("Access-Control-Allow-Methods = %q; only a preflight carries it", got)
	}
}

func TestARequestWithoutAnOriginIsUntouched(t *testing.T) {
	route, arrived := reachedTheRoute()
	request := httptest.NewRequest(http.MethodGet, "/api/resources", nil)
	recorder := httptest.NewRecorder()

	allowCrossOrigin(frontendOrigins)(route).ServeHTTP(recorder, request)

	if !*arrived {
		t.Fatal("the request never reached the route")
	}
	if header := recorder.Header().Get("Vary"); header != "" {
		t.Errorf("Vary = %q; a same-origin request should be left alone", header)
	}
}

func TestEveryAnswerToACrossOriginRequestVariesByOrigin(t *testing.T) {
	for _, origin := range []string{"http://localhost:23000", "http://somewhere.else"} {
		route, _ := reachedTheRoute()
		request := httptest.NewRequest(http.MethodGet, "/api/resources", nil)
		request.Header.Set("Origin", origin)
		recorder := httptest.NewRecorder()

		allowCrossOrigin(frontendOrigins)(route).ServeHTTP(recorder, request)

		// Including the refusal: without this a cache could serve one origin's answer to
		// another, which would hand out the wrong verdict.
		if values := recorder.Header().Values("Vary"); len(values) != 3 {
			t.Errorf("origin %s: Vary = %v, want three entries", origin, values)
		}
	}
}
