package webhook

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/platform/javatext"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// testPayload is the body a test delivery carries. Its members are in the order the Java
// payload class declares them. The instants are written the way Jackson writes a
// ZonedDateTime with no pattern declared on it — full precision, trailing zeros trimmed —
// because neither of these classes declares one.
type testPayload struct {
	EventType string            `json:"eventType"`
	Timestamp wire.EntityMoment `json:"timestamp"`
	WebhookID string            `json:"webhookId"`
	Data      testPayloadData   `json:"data"`
}

type testPayloadData struct {
	Message   string            `json:"message"`
	Timestamp wire.EntityMoment `json:"timestamp"`
	WebhookID int64             `json:"webhookId"`
}

// deliverTest sends one test delivery, records the attempt in the log, and reports whether
// the receiver accepted it. A receiver that cannot be reached at all is recorded too, with
// no status and the reason in place of a body, as the Java service records it.
func (feature *Feature) deliverTest(requestContext context.Context, workspace Changing,
	configuration Configuration, secret string) error {

	now := time.Now()
	payload := testPayload{
		EventType: "ALL",
		Timestamp: wire.NewEntityMoment(now),
		WebhookID: javatext.Identifier(configuration.Identifier),
		Data: testPayloadData{
			Message:   "This is a test event",
			Timestamp: wire.NewEntityMoment(now),
			WebhookID: configuration.Identifier,
		},
	}

	body, err := wire.Marshal(payload)
	if err != nil {
		return err
	}

	statusCode, answered, reachErr := feature.send(requestContext, valueOrEmpty(configuration.URL),
		string(body), secret)

	delivery := Delivery{
		WebhookID:  configuration.Identifier,
		ResourceID: configuration.ResourceID,
		EventType:  "ALL",
		Payload:    string(body),
	}

	if reachErr != nil {
		delivery.Response = "Request failed: " + reachErr.Error()
		delivery.Succeeded = false

		if err := workspace.Webhooks.RecordDelivery(requestContext, delivery); err != nil {
			return err
		}
		return errDeliveryFailed
	}

	delivery.StatusCode = &statusCode
	delivery.Response = answered
	delivery.Succeeded = statusCode >= 200 && statusCode < 300

	if err := workspace.Webhooks.RecordDelivery(requestContext, delivery); err != nil {
		return err
	}

	// A refusal is recorded and then reported as a plain failure, because the Java handler
	// has nothing but "it did not work" to say about it. backend-next-steps.md section 7
	// asks for the receiver's own answer to be passed back instead.
	if !delivery.Succeeded {
		return errDeliveryFailed
	}

	return nil
}

// send posts a signed payload to a receiver and returns what it said.
func (feature *Feature) send(requestContext context.Context, address string, payload string,
	secret string) (int, string, error) {

	sendContext, stopWaiting := context.WithTimeout(requestContext, deliveryTimeLimit)
	defer stopWaiting()

	request, err := http.NewRequestWithContext(sendContext, http.MethodPost, address,
		bytes.NewReader([]byte(payload)))
	if err != nil {
		return 0, "", err
	}

	request.Header.Set("Content-Type", "application/json")
	if secret != "" {
		request.Header.Set("X-Webhook-Signature", SignPayload(payload, secret))
	}

	response, err := feature.receivers.Do(request)
	if err != nil {
		return 0, "", err
	}
	defer response.Body.Close()

	answered, err := io.ReadAll(response.Body)
	if err != nil {
		return response.StatusCode, "", err
	}

	return response.StatusCode, string(answered), nil
}
