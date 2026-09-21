package wire

import (
	"bytes"
	"encoding/json"
	"net/http"
)

// ContentTypeJSON is the content type the Java backend sends with every JSON body.
const ContentTypeJSON = "application/json"

// Marshal encodes a value the way Jackson does: characters such as <, > and & are
// written as they are, where Go's encoding/json would escape them by default.
func Marshal(payload any) ([]byte, error) {
	var buffer bytes.Buffer

	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(payload); err != nil {
		return nil, err
	}

	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n")), nil
}

// WriteJSON sends a JSON body with the given status code.
func WriteJSON(responseWriter http.ResponseWriter, statusCode int, payload any) error {
	body, err := Marshal(payload)
	if err != nil {
		return err
	}

	responseWriter.Header().Set("Content-Type", ContentTypeJSON)
	responseWriter.WriteHeader(statusCode)
	_, err = responseWriter.Write(body)
	return err
}

// WriteStatusOnly sends a status code with no body and no Content-Type, which is what
// Spring produces for a ResponseEntity built without one, such as a missing event.
func WriteStatusOnly(responseWriter http.ResponseWriter, statusCode int) {
	responseWriter.WriteHeader(statusCode)
}
