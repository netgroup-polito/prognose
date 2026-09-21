package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"

	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// UnreadableBody is a request body the service could not turn into the payload it expected.
// Java answers 500 for these, because Spring's parse failure reaches the catch-all handler
// rather than the validation one, and the message repeats Jackson's complaint word for
// word. Those words are reproduced here so that a client sees the same text; see
// RECORDED-BEHAVIOUR.md for the measurements they come from.
type UnreadableBody struct {
	Complaint string
}

func (failure UnreadableBody) Error() string {
	return failure.Complaint
}

// ReadJSONBody decodes a request body into the payload, reporting an UnreadableBody with
// Jackson's wording when it cannot. JavaSignature is the Java method the Spring service
// names when the body is missing entirely.
func ReadJSONBody(request *http.Request, payload any, javaSignature string) error {
	raw, err := readAll(request)
	if err != nil {
		return UnreadableBody{Complaint: "Required request body is missing: " + javaSignature}
	}

	if len(raw) == 0 {
		return UnreadableBody{Complaint: "Required request body is missing: " + javaSignature}
	}

	if len(strings.TrimSpace(string(raw))) == 0 {
		return UnreadableBody{Complaint: "JSON parse error: No content to map due to end-of-input"}
	}

	if complaint := describeSyntax(raw); complaint != "" {
		return UnreadableBody{Complaint: "JSON parse error: " + complaint}
	}

	if err := json.Unmarshal(raw, payload); err != nil {
		return UnreadableBody{Complaint: "JSON parse error: " + describeMismatch(raw, err)}
	}

	return nil
}

// WriteUnreadableBodyFailure answers an unreadable body the way the Java catch-all does.
func WriteUnreadableBodyFailure(responseWriter http.ResponseWriter, failure error) {
	var unreadable UnreadableBody
	if !errors.As(failure, &unreadable) {
		unreadable = UnreadableBody{Complaint: failure.Error()}
	}

	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError,
		wire.NewAPIResponse(false, "An unexpected error occurred: "+unreadable.Complaint))
}

// describeSyntax returns Jackson's complaint about the first character that cannot start
// what the parser expects there, or an empty text when the document parses.
func describeSyntax(raw []byte) string {
	text := strings.TrimLeft(string(raw), " \t\r\n")
	if text == "" {
		return ""
	}

	if !strings.HasPrefix(text, "{") && !strings.HasPrefix(text, "[") &&
		!strings.HasPrefix(text, `"`) && !startsAValue(rune(text[0])) {
		return fmt.Sprintf("Unrecognized token '%s': was expecting (JSON String, Number, Array, Object or token 'null', 'true' or 'false')",
			firstWord(text))
	}

	var anything any
	err := json.Unmarshal(raw, &anything)
	if err == nil {
		return ""
	}

	var syntaxFailure *json.SyntaxError
	if !errors.As(err, &syntaxFailure) {
		return ""
	}

	offending, expectation := offendingCharacter(raw, int(syntaxFailure.Offset))
	if offending == 0 {
		return "Unexpected end-of-input: expected close marker for Object"
	}

	return fmt.Sprintf("Unexpected character ('%c' (code %d)): %s", offending, offending, expectation)
}

// offendingCharacter finds the character the parser stopped at and what it was looking for
// there: a member name after an opening brace or a comma, and a value after a colon.
func offendingCharacter(raw []byte, offset int) (rune, string) {
	position := offset - 1
	if position >= len(raw) {
		position = len(raw) - 1
	}
	for position >= 0 && unicode.IsSpace(rune(raw[position])) {
		position--
	}
	if position < 0 {
		return 0, ""
	}

	expectation := "expected a value"
	for before := position - 1; before >= 0; before-- {
		symbol := rune(raw[before])
		if unicode.IsSpace(symbol) {
			continue
		}
		if symbol == '{' || symbol == ',' {
			expectation = "was expecting double-quote to start field name"
		}
		break
	}

	return rune(raw[position]), expectation
}

// describeMismatch returns Jackson's complaint about a value of the wrong type. Go reports
// the Go type and the member; the message names the Java type the member maps to.
func describeMismatch(raw []byte, failure error) string {
	var instantFailure wire.InstantParseFailure
	if errors.As(failure, &instantFailure) {
		return fmt.Sprintf("Cannot deserialize value of type `java.time.ZonedDateTime` from String %q: "+
			"Failed to deserialize java.time.ZonedDateTime: (java.time.format.DateTimeParseException) "+
			"Text '%s' could not be parsed at index 0", instantFailure.Text, instantFailure.Text)
	}

	var typeFailure *json.UnmarshalTypeError
	if !errors.As(failure, &typeFailure) {
		return failure.Error()
	}

	if typeFailure.Value == "array" && typeFailure.Field == "" {
		return fmt.Sprintf("Cannot deserialize value of type `%s` from Array value (token `JsonToken.START_ARRAY`)",
			javaTypeOfPayload(typeFailure.Type.String()))
	}

	offered := valueAt(raw, typeFailure.Offset)
	switch javaTypeOfMember(typeFailure.Type.String()) {
	case "java.time.ZonedDateTime":
		return fmt.Sprintf("Cannot deserialize value of type `java.time.ZonedDateTime` from String %s: "+
			"Failed to deserialize java.time.ZonedDateTime: (java.time.format.DateTimeParseException) "+
			"Text '%s' could not be parsed at index 0", offered, strings.Trim(offered, `"`))
	default:
		javaType := javaTypeOfMember(typeFailure.Type.String())
		return fmt.Sprintf("Cannot deserialize value of type `%s` from String %s: not a valid `%s` value",
			javaType, offered, javaType)
	}
}

func javaTypeOfMember(goType string) string {
	switch goType {
	case "int64", "*int64":
		return "java.lang.Long"
	case "int", "*int":
		return "java.lang.Integer"
	case "bool", "*bool":
		return "java.lang.Boolean"
	case "wire.UTCMilliseconds", "*wire.UTCMilliseconds":
		return "java.time.ZonedDateTime"
	default:
		return goType
	}
}

func javaTypeOfPayload(goType string) string {
	trimmed := strings.TrimPrefix(goType, "*")
	if index := strings.LastIndex(trimmed, "."); index >= 0 {
		trimmed = trimmed[index+1:]
	}

	return "it.polito.cloudresources.be.dto." + trimmed
}

func valueAt(raw []byte, offset int64) string {
	end := int(offset)
	if end > len(raw) {
		end = len(raw)
	}

	start := end - 1
	for start >= 0 && raw[start] != ':' && raw[start] != ',' && raw[start] != '[' {
		start--
	}

	return strings.TrimSpace(string(raw[start+1 : end]))
}

func startsAValue(symbol rune) bool {
	return symbol == '-' || unicode.IsDigit(symbol)
}

func firstWord(text string) string {
	for index, symbol := range text {
		if !unicode.IsLetter(symbol) {
			return text[:index]
		}
	}
	return text
}

func readAll(request *http.Request) ([]byte, error) {
	if request.Body == nil {
		return nil, errors.New("no body")
	}

	return io.ReadAll(request.Body)
}

// WriteText answers with a plain string body, the way Spring does when a handler returns
// ResponseEntity.body(String) rather than an object.
func WriteText(responseWriter http.ResponseWriter, status int, message string) {
	responseWriter.Header().Set("Content-Type", "text/plain;charset=UTF-8")
	responseWriter.WriteHeader(status)
	_, _ = responseWriter.Write([]byte(message))
}
