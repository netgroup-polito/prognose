package web

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// IdentifierFromPath reads a numeric path parameter. When it is not a number the caller
// gets the answer Spring gives for the same request, which is a 500 describing the failed
// conversion, and the handler should stop.
func IdentifierFromPath(responseWriter http.ResponseWriter, request *http.Request, name string) (int64, bool) {
	rawValue := chi.URLParam(request, name)

	identifier, err := strconv.ParseInt(rawValue, 10, 64)
	if err != nil {
		WriteConversionFailure(responseWriter, rawValue)
		return 0, false
	}

	return identifier, true
}

// WriteEnumConversionFailure reports a query parameter whose value is not one of the
// accepted names, using the message Spring produces for an enum it cannot convert.
func WriteEnumConversionFailure(responseWriter http.ResponseWriter, rawValue string, javaType string) {
	message := "An unexpected error occurred: Failed to convert value of type 'java.lang.String' " +
		"to required type '" + javaType + "'; Failed to convert from type [java.lang.String] " +
		"to type [@org.springframework.web.bind.annotation.RequestParam " + javaType + "] " +
		"for value [" + rawValue + "]"

	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false, message))
}

// WriteInstantConversionFailure reports a query parameter that is not a readable instant,
// using the message Spring produces for a ZonedDateTime it cannot convert.
func WriteInstantConversionFailure(responseWriter http.ResponseWriter, rawValue string) {
	message := "An unexpected error occurred: Failed to convert value of type 'java.lang.String' " +
		"to required type 'java.time.ZonedDateTime'; Failed to convert from type [java.lang.String] " +
		"to type [@org.springframework.web.bind.annotation.RequestParam " +
		"@org.springframework.format.annotation.DateTimeFormat java.time.ZonedDateTime] " +
		"for value [" + rawValue + "]"

	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false, message))
}

// WriteIntegerConversionFailure reports a query parameter that should be a whole number.
func WriteIntegerConversionFailure(responseWriter http.ResponseWriter, rawValue string) {
	message := "An unexpected error occurred: Failed to convert value of type 'java.lang.String' " +
		"to required type 'int'; For input string: \"" + rawValue + "\""

	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false, message))
}

// WriteBooleanConversionFailure reports a query parameter that should be true or false.
func WriteBooleanConversionFailure(responseWriter http.ResponseWriter, rawValue string, name string) {
	message := "An unexpected error occurred: Failed to convert value of type 'java.lang.String' " +
		"to required type 'boolean'; Invalid boolean value [" + rawValue + "]"

	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false, message))
}

// WriteMissingParameterFailure reports a required query parameter that was not sent.
func WriteMissingParameterFailure(responseWriter http.ResponseWriter, name string, javaType string) {
	message := "An unexpected error occurred: Required request parameter '" + name +
		"' for method parameter type " + javaType + " is not present"

	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false, message))
}

// WriteConversionFailure reports a path parameter that is not a number the way Spring does.
func WriteConversionFailure(responseWriter http.ResponseWriter, rawValue string) {
	message := "An unexpected error occurred: Failed to convert value of type 'java.lang.String' " +
		"to required type 'java.lang.Long'; For input string: \"" + rawValue + "\""

	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false, message))
}

// PathValue returns a placeholder from the route pattern, such as the id in /users/{id}.
func PathValue(request *http.Request, name string) string {
	return chi.URLParam(request, name)
}
