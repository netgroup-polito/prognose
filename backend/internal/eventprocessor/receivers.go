package eventprocessor

import (
	"context"

	"github.com/netgroup-polito/prognose/backend/internal/webhook"
)

// receiverSource answers who should hear about something happening to a booking.
type receiverSource interface {
	For(callContext context.Context, booking Booking, eventType string) ([]Receiver, error)
}

// storedReceivers are the webhooks in webhook_configs, chosen by the Java service's query.
type storedReceivers struct {
	store *Store
}

func (stored storedReceivers) For(callContext context.Context, booking Booking,
	eventType string) ([]Receiver, error) {

	return stored.store.ReceiversFor(callContext, booking.ResourceID, eventType)
}

// staticReceivers are the provisioners in PROVISIONERS_FILE, chosen by event type, the name
// of the resource's type and the site.
type staticReceivers struct {
	provisioners *webhook.StaticProvisioners
}

func (static staticReceivers) For(_ context.Context, booking Booking,
	eventType string) ([]Receiver, error) {

	var receivers []Receiver
	for _, provisioner := range static.provisioners.Serving(eventType, booking.ResourceTypeName,
		booking.SiteID) {

		name, address, secret := provisioner.Name, provisioner.URL, provisioner.Secret()
		receivers = append(receivers, Receiver{
			Identifier: provisioner.Identifier,
			Name:       &name,
			URL:        &address,
			Secret:     &secret,
		})
	}
	return receivers, nil
}
