package eventprocessor

import (
	"context"
	"strconv"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// payload is the body a receiver is sent.
//
// The members are in the order the Java payload class declares them, because Jackson writes
// them in that order and a receiver reading the raw body should see no difference. Nothing is
// omitted when empty: the event processor configures no inclusion rule, so Jackson writes
// every member, nulls included.
//
// The instants are written the way Jackson writes a ZonedDateTime with no pattern declared —
// full precision, trailing zeros trimmed — which is what wire.EntityMoment produces.
type payload struct {
	EventType string            `json:"eventType"`
	Timestamp wire.EntityMoment `json:"timestamp"`
	EventID   string            `json:"eventId"`
	WebhookID int64             `json:"webhookId"`

	UserID   *string  `json:"userId"`
	Username *string  `json:"username"`
	Email    *string  `json:"email"`
	SSHKeys  []string `json:"sshKeys"`

	OperatingSystem *string `json:"operatingSystem"`
	ImageURL        *string `json:"imageUrl"`
	ChecksumURL     *string `json:"checksumUrl"`
	ChecksumType    *string `json:"checksumType"`

	EventTitle       *string           `json:"eventTitle"`
	EventDescription *string           `json:"eventDescription"`
	EventStart       wire.EntityMoment `json:"eventStart"`
	EventEnd         wire.EntityMoment `json:"eventEnd"`
	CustomParameters *string           `json:"customParameters"`

	ResourceID       *int64  `json:"resourceId"`
	ResourceName     *string `json:"resourceName"`
	ResourceSpecs    *string `json:"resourceSpecs"`
	ResourceLocation *string `json:"resourceLocation"`
	SiteID           *string `json:"siteId"`
	SiteName         *string `json:"siteName"`
	ResourceType     *string `json:"resourceType"`
}

// describe builds the body for one delivery.
//
// Every lookup here fails softly, as the Java service does: a directory that cannot be reached
// leaves the username, the email or the site name null and the delivery goes out anyway. That
// is worth knowing when reading a payload with nulls in it — it does not mean the data is
// missing, it may mean Keycloak refused the question.
func (processor *Processor) describe(callContext context.Context, eventType string,
	booking Booking, webhookID int64) payload {

	body := payload{
		EventType: eventType,
		// Read fresh, not taken from the sweep, because the Java payload calls now() itself.
		Timestamp:        wire.NewEntityMoment(time.Now()),
		EventID:          strconv.FormatInt(booking.Identifier, 10),
		WebhookID:        webhookID,
		UserID:           booking.KeycloakID,
		SSHKeys:          []string{},
		OperatingSystem:  booking.OperatingSystem,
		ImageURL:         booking.ImageURL,
		ChecksumURL:      booking.ChecksumURL,
		ChecksumType:     booking.ChecksumType,
		EventTitle:       booking.Title,
		EventDescription: booking.Description,
		EventStart:       wire.NewEntityMoment(booking.Start),
		EventEnd:         wire.NewEntityMoment(booking.End),
		CustomParameters: booking.CustomParameters,
		ResourceID:       &booking.ResourceID,
		ResourceName:     booking.ResourceName,
		ResourceSpecs:    booking.ResourceSpecs,
		ResourceLocation: booking.ResourceLocation,
		SiteID:           booking.SiteID,
		ResourceType:     booking.ResourceTypeName,
	}

	if booking.KeycloakID != nil {
		if person, found := processor.directory.Person(callContext, *booking.KeycloakID); found {
			body.Username = person.Username
			body.Email = person.Email
		} else {
			processor.logger.Warn("no directory entry for the owner of a booking",
				"user.id", *booking.KeycloakID, "booking.id", booking.Identifier)
		}

		if keys, err := processor.store.SSHKeysOf(callContext, *booking.KeycloakID); err != nil {
			processor.logger.Error("could not read the owner's public keys",
				"user.id", *booking.KeycloakID, "error.message", err.Error())
		} else {
			body.SSHKeys = keys
		}
	}

	if booking.SiteID != nil {
		if site, found := processor.directory.SiteByIdentifier(callContext, *booking.SiteID); found {
			body.SiteName = site.Name
		}
	}

	return body
}
