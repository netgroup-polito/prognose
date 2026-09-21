package web_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
)

var errDependencyUnreachable = errors.New("the database is unreachable")

func newTestHandler() http.Handler {
	return web.NewHandler(web.HandlerOptions{
		Logger:   slog.New(slog.NewJSONHandler(io.Discard, nil)),
		Features: []web.Feature{web.NewHealthHandler()},
	})
}

func sendRequest(t *testing.T, method string, path string) *http.Response {
	t.Helper()

	recorder := httptest.NewRecorder()
	newTestHandler().ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
	return recorder.Result()
}

func readBody(t *testing.T, response *http.Response) string {
	t.Helper()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("reading the body failed: %v", err)
	}
	defer response.Body.Close()
	return string(body)
}

func TestActuatorAnswersMatchTheRecordedJavaResponses(t *testing.T) {
	recordedAnswers := map[string]string{
		"/api/actuator/health":           `{"status":"UP","groups":["liveness","readiness"]}`,
		"/api/actuator/health/liveness":  `{"status":"UP"}`,
		"/api/actuator/health/readiness": `{"status":"UP"}`,
	}

	for path, recordedBody := range recordedAnswers {
		response := sendRequest(t, http.MethodGet, path)

		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s: got status %d", path, response.StatusCode)
		}
		if contentType := response.Header.Get("Content-Type"); contentType != web.ActuatorContentType {
			t.Fatalf("%s: got Content-Type %q, want %q", path, contentType, web.ActuatorContentType)
		}
		if body := readBody(t, response); body != recordedBody {
			t.Fatalf("%s: got  %s\nwant %s", path, body, recordedBody)
		}
	}
}

func TestReadinessReportsDownWhenADependencyIsUnreachable(t *testing.T) {
	failingCheck := func(requestContext context.Context) error { return errDependencyUnreachable }
	handler := web.NewHandler(web.HandlerOptions{
		Logger:   slog.New(slog.NewJSONHandler(io.Discard, nil)),
		Features: []web.Feature{web.NewHealthHandler(failingCheck)},
	})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/actuator/health/readiness", nil))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("got status %d, want 503", recorder.Code)
	}
	if recorder.Body.String() != `{"status":"DOWN"}` {
		t.Fatalf("got %s", recorder.Body.String())
	}
}

func TestUnknownRoutesAnswerLikeSpringsMissingStaticResource(t *testing.T) {
	cases := map[string]string{
		"/api/nope": `{"success":false,"message":"An unexpected error occurred: No static resource nope."}`,
		"/api/a/b":  `{"success":false,"message":"An unexpected error occurred: No static resource a/b."}`,
		"/api/":     `{"success":false,"message":"An unexpected error occurred: No static resource ."}`,
	}

	for path, recordedBody := range cases {
		response := sendRequest(t, http.MethodGet, path)

		if response.StatusCode != http.StatusInternalServerError {
			t.Fatalf("%s: got status %d, want 500", path, response.StatusCode)
		}
		if body := readBody(t, response); body != recordedBody {
			t.Fatalf("%s: got  %s\nwant %s", path, body, recordedBody)
		}
	}
}

func TestUnsupportedMethodsAnswerLikeSpring(t *testing.T) {
	response := sendRequest(t, http.MethodPatch, "/api/actuator/health")

	if response.StatusCode != http.StatusInternalServerError {
		t.Fatalf("got status %d, want 500", response.StatusCode)
	}

	recorded := `{"success":false,"message":"An unexpected error occurred: Request method 'PATCH' is not supported"}`
	if body := readBody(t, response); body != recorded {
		t.Fatalf("got  %s\nwant %s", body, recorded)
	}
}
