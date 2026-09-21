package wire

// APIResponse is the envelope the Java backend returns from most endpoints that do not
// return an entity: a success flag, a message, and an optional payload. A nil Data is
// left out of the JSON entirely, matching Jackson's non-null property inclusion, while
// a Data holding false or zero is still written.
type APIResponse struct {
	Success bool
	Message string
	Data    any
}

// NewAPIResponse builds an envelope without a payload.
func NewAPIResponse(success bool, message string) APIResponse {
	return APIResponse{Success: success, Message: message}
}

// NewAPIResponseWithData builds an envelope carrying a payload.
func NewAPIResponseWithData(success bool, message string, data any) APIResponse {
	return APIResponse{Success: success, Message: message, Data: data}
}

// MarshalJSON writes success, message and data in that order, omitting data when absent.
func (response APIResponse) MarshalJSON() ([]byte, error) {
	if response.Data == nil {
		return Marshal(struct {
			Success bool   `json:"success"`
			Message string `json:"message"`
		}{response.Success, response.Message})
	}

	return Marshal(struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Data    any    `json:"data"`
	}{response.Success, response.Message, response.Data})
}

// ValidationFailures is the payload that goes in the data member when a request body
// fails validation: one message per rejected field. Go writes the fields in alphabetical
// order, where Java writes them in hash order; the order of members inside a JSON object
// carries no meaning, so the parity validator compares these by key rather than by byte.
type ValidationFailures map[string]string
