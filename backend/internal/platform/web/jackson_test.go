package web_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

const eventSignature = "public org.springframework.http.ResponseEntity<java.lang.Object> " +
	"it.polito.cloudresources.be.controller.EventController.createEvent(" +
	"it.polito.cloudresources.be.dto.EventDTO,org.springframework.security.core.Authentication)"

type eventPayload struct {
	Title      *string               `json:"title"`
	Start      *wire.UTCMilliseconds `json:"start"`
	ResourceID *int64                `json:"resourceId"`
}

// TestUnreadableBodiesRepeatJacksonsWording pins the messages to what the running Java
// service answered on 2026-09-19; each expectation is a response measured, not guessed.
func TestUnreadableBodiesRepeatJacksonsWording(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		expected string
	}{
		{
			name:     "a brace followed by an unquoted name",
			body:     "{nope",
			expected: "JSON parse error: Unexpected character ('n' (code 110)): was expecting double-quote to start field name",
		},
		{
			name:     "a value that is not JSON at all",
			body:     "not json",
			expected: "JSON parse error: Unrecognized token 'not': was expecting (JSON String, Number, Array, Object or token 'null', 'true' or 'false')",
		},
		{
			name:     "a member with no value",
			body:     `{"title": }`,
			expected: "JSON parse error: Unexpected character ('}' (code 125)): expected a value",
		},
		{
			name:     "a number written as a word",
			body:     `{"resourceId": "abc"}`,
			expected: "JSON parse error: Cannot deserialize value of type `java.lang.Long` from String \"abc\": not a valid `java.lang.Long` value",
		},
		{
			name: "a date that cannot be read",
			body: `{"start":"nonsense"}`,
			expected: "JSON parse error: Cannot deserialize value of type `java.time.ZonedDateTime` from String \"nonsense\": " +
				"Failed to deserialize java.time.ZonedDateTime: (java.time.format.DateTimeParseException) " +
				"Text 'nonsense' could not be parsed at index 0",
		},
		{
			name:     "no body at all",
			body:     "",
			expected: "Required request body is missing: " + eventSignature,
		},
		{
			name:     "a body of nothing but a space",
			body:     " ",
			expected: "JSON parse error: No content to map due to end-of-input",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/api/events", strings.NewReader(testCase.body))

			var payload eventPayload
			err := web.ReadJSONBody(request, &payload, eventSignature)
			if err == nil {
				t.Fatalf("expected %q to be refused", testCase.body)
			}

			if err.Error() != testCase.expected {
				t.Errorf("wrong complaint\n want: %s\n  got: %s", testCase.expected, err.Error())
			}
		})
	}
}

func TestAnUnreadableBodyIsAnsweredWithFiveHundred(t *testing.T) {
	recorder := httptest.NewRecorder()
	web.WriteUnreadableBodyFailure(recorder, web.UnreadableBody{Complaint: "JSON parse error: x"})

	if recorder.Code != 500 {
		t.Errorf("want status 500, got %d", recorder.Code)
	}

	const expected = `{"success":false,"message":"An unexpected error occurred: JSON parse error: x"}`
	if recorder.Body.String() != expected {
		t.Errorf("wrong body\n want: %s\n  got: %s", expected, recorder.Body.String())
	}
}

func TestAReadableBodyIsAccepted(t *testing.T) {
	request := httptest.NewRequest("POST", "/api/events",
		strings.NewReader(`{"title":"a booking","resourceId":7}`))

	var payload eventPayload
	if err := web.ReadJSONBody(request, &payload, eventSignature); err != nil {
		t.Fatalf("a valid body was refused: %v", err)
	}

	if payload.Title == nil || *payload.Title != "a booking" {
		t.Errorf("the title was not read: %v", payload.Title)
	}
	if payload.ResourceID == nil || *payload.ResourceID != 7 {
		t.Errorf("the resource was not read: %v", payload.ResourceID)
	}
}
