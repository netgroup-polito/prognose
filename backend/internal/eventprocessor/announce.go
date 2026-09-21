package eventprocessor

import (
	"bytes"
	"context"
	"io"
	"net/http"

	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
	"github.com/netgroup-polito/prognose/backend/internal/webhook"
)

// announce sends one delivery to every receiver interested in this booking.
//
// Nothing here reports failure upward, and that is deliberate rather than an oversight: the
// Java service catches every exception per receiver and carries on, so the caller marks the
// booking announced whatever happened. Changing it would be a behaviour change, and a welcome
// one — see docs and backend-next-steps.md section 1 — but not part of this port.
func (processor *Processor) announce(runContext context.Context, eventType string, booking Booking) {
	receivers, err := processor.store.ReceiversFor(runContext, booking.ResourceID, eventType)
	if err != nil {
		processor.logger.Error("could not look up who to tell about a booking",
			"booking.id", booking.Identifier, "event.type", eventType,
			"error.message", err.Error())
		return
	}

	if len(receivers) == 0 {
		return
	}

	for _, receiver := range receivers {
		processor.deliver(runContext, eventType, booking, receiver)
	}
}

func (processor *Processor) deliver(runContext context.Context, eventType string,
	booking Booking, receiver Receiver) {

	body, err := wire.Marshal(processor.describe(runContext, eventType, booking, receiver.Identifier))
	if err != nil {
		processor.logger.Error("could not build a delivery",
			"booking.id", booking.Identifier, "webhook.id", receiver.Identifier,
			"error.message", err.Error())
		return
	}

	address := ""
	if receiver.URL != nil {
		address = *receiver.URL
	}

	request, err := http.NewRequestWithContext(runContext, http.MethodPost, address,
		bytes.NewReader(body))
	if err != nil {
		processor.logger.Error("could not address a delivery",
			"webhook.id", receiver.Identifier, "error.message", err.Error())
		return
	}

	request.Header.Set("Content-Type", "application/json")
	if receiver.Secret != nil && *receiver.Secret != "" {
		// The same scheme the API uses, and the same one the receivers verify: base64 of
		// HMAC-SHA256 over the exact bytes being sent.
		request.Header.Set("X-Webhook-Signature", webhook.SignPayload(string(body), *receiver.Secret))
	}

	response, err := processor.receivers.Do(request)
	if err != nil {
		// Swallowed, as in Java. The booking is still about to be marked announced.
		processor.logger.Error("a delivery never arrived",
			"booking.id", booking.Identifier, "webhook.id", receiver.Identifier,
			"event.type", eventType, "error.message", err.Error())
		return
	}
	defer response.Body.Close()

	answered, _ := io.ReadAll(response.Body)

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		processor.logger.Warn("a delivery was refused",
			"booking.id", booking.Identifier, "webhook.id", receiver.Identifier,
			"event.type", eventType, "http.response.status_code", response.StatusCode,
			"response.body", string(answered))
		return
	}

	processor.logger.Info("announced a booking",
		"booking.id", booking.Identifier, "webhook.id", receiver.Identifier,
		"event.type", eventType, "http.response.status_code", response.StatusCode)
}
