package wire_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

func TestValidationFailuresCarryTheSameFieldsAsTheRecordedResponseBody(t *testing.T) {
	failures := wire.ValidationFailures{
		"end":        "End date is required",
		"resourceId": "Resource is required",
		"start":      "Start date is required",
		"title":      "Title is required",
	}

	body, err := wire.Marshal(wire.NewAPIResponseWithData(false, "Validation failed", failures))
	if err != nil {
		t.Fatalf("marshalling failed: %v", err)
	}

	expected := `{"success":false,"message":"Validation failed","data":{"end":"End date is required","resourceId":"Resource is required","start":"Start date is required","title":"Title is required"}}`
	if string(body) != expected {
		t.Fatalf("got  %s\nwant %s", body, expected)
	}
}

func TestAPIResponseOmitsAbsentDataButKeepsFalseData(t *testing.T) {
	withoutData, err := wire.Marshal(wire.NewAPIResponse(true, "Event deleted successfully"))
	if err != nil {
		t.Fatalf("marshalling failed: %v", err)
	}
	if string(withoutData) != `{"success":true,"message":"Event deleted successfully"}` {
		t.Fatalf("got %s", withoutData)
	}

	conflictFound := false
	withFalseData, err := wire.Marshal(wire.NewAPIResponseWithData(true,
		"The selected time period conflicts with existing bookings", &conflictFound))
	if err != nil {
		t.Fatalf("marshalling failed: %v", err)
	}
	expected := `{"success":true,"message":"The selected time period conflicts with existing bookings","data":false}`
	if string(withFalseData) != expected {
		t.Fatalf("got  %s\nwant %s", withFalseData, expected)
	}
}

func TestInstantsMatchTheRecordedEventTimestamps(t *testing.T) {
	instant := wire.NewUTCMilliseconds(time.Date(2026, time.September, 17, 9, 0, 0, 0, time.FixedZone("CEST", 2*60*60)))

	body, err := wire.Marshal(instant)
	if err != nil {
		t.Fatalf("marshalling failed: %v", err)
	}

	if string(body) != `"2026-09-17T07:00:00.000Z"` {
		t.Fatalf("got %s, want \"2026-09-17T07:00:00.000Z\"", body)
	}
}

func TestInstantsReadBackWhatTheFrontendSends(t *testing.T) {
	var instant wire.UTCMilliseconds

	if err := instant.UnmarshalJSON([]byte(`"2026-09-17T09:00:00.000+02:00"`)); err != nil {
		t.Fatalf("reading failed: %v", err)
	}

	body, err := wire.Marshal(instant)
	if err != nil {
		t.Fatalf("marshalling failed: %v", err)
	}
	if string(body) != `"2026-09-17T07:00:00.000Z"` {
		t.Fatalf("got %s", body)
	}
}

func TestMarshalLeavesHTMLCharactersAlone(t *testing.T) {
	body, err := wire.Marshal(map[string]string{"specs": "cpu: 2 x EPYC & 512 GB <ram>"})
	if err != nil {
		t.Fatalf("marshalling failed: %v", err)
	}

	unescaped := `{"specs":"cpu: 2 x EPYC & 512 GB <ram>"}`
	if string(body) != unescaped {
		t.Fatalf("got  %s\nwant %s", body, unescaped)
	}
}

func TestStatusOnlyResponsesCarryNoBodyAndNoContentType(t *testing.T) {
	recorder := httptest.NewRecorder()

	wire.WriteStatusOnly(recorder, http.StatusNotFound)

	result := recorder.Result()
	defer result.Body.Close()

	if result.StatusCode != http.StatusNotFound {
		t.Fatalf("got status %d", result.StatusCode)
	}
	if contentType := result.Header.Get("Content-Type"); contentType != "" {
		t.Fatalf("got Content-Type %q, want none", contentType)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("got body %q, want none", recorder.Body.String())
	}
}

func TestEntityInstantsTrimTheirFraction(t *testing.T) {
	recorded := map[string]time.Time{
		`"2026-09-18T10:00:00Z"`:        time.Date(2026, time.September, 18, 10, 0, 0, 0, time.UTC),
		`"2026-09-18T10:02:00.25Z"`:     time.Date(2026, time.September, 18, 10, 2, 0, 250000000, time.UTC),
		`"2026-09-18T11:40:45.465042Z"`: time.Date(2026, time.September, 18, 11, 40, 45, 465042000, time.UTC),
	}

	for expected, instant := range recorded {
		body, err := wire.Marshal(wire.NewEntityMoment(instant))
		if err != nil {
			t.Fatalf("marshalling failed: %v", err)
		}
		if string(body) != expected {
			t.Fatalf("got %s, want %s", body, expected)
		}
	}
}

func TestPayloadInstantsAlwaysCarryThreeDigits(t *testing.T) {
	instant := time.Date(2026, time.September, 18, 10, 2, 0, 250000000, time.UTC)

	body, err := wire.Marshal(wire.NewUTCMilliseconds(instant))
	if err != nil {
		t.Fatalf("marshalling failed: %v", err)
	}
	if string(body) != `"2026-09-18T10:02:00.250Z"` {
		t.Fatalf("got %s", body)
	}
}
