package eventprocessor

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/identity"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// The expected shape was taken from a payload the Java service really sent, captured by the
// reference receiver during an end-to-end run on 2026-09-21. The receivers read the raw body,
// so the member order and the treatment of empty values are part of the contract, not
// presentation.

type emptyDirectory struct{}

func (emptyDirectory) Person(context.Context, string) (identity.Person, bool) {
	return identity.Person{}, false
}

func (emptyDirectory) SiteByIdentifier(context.Context, string) (identity.Site, bool) {
	return identity.Site{}, false
}

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func text(value string) *string { return &value }

func TestAPayloadIsWrittenInTheOrderReceiversExpect(t *testing.T) {
	processor := &Processor{directory: emptyDirectory{}, logger: quiet()}

	booking := Booking{
		Identifier:       6,
		Title:            text("Kernel build test"),
		Description:      text("Kernel build test on srv-cpu-04"),
		Start:            time.Date(2026, 9, 20, 23, 23, 50, 653000000, time.UTC),
		End:              time.Date(2026, 9, 21, 3, 18, 50, 653000000, time.UTC),
		OperatingSystem:  text("Ubuntu 24.04 LTS"),
		ImageURL:         text("https://example.invalid/noble.img"),
		ChecksumURL:      text("https://example.invalid/SHA256SUMS"),
		ChecksumType:     text("sha256"),
		ResourceID:       4,
		ResourceName:     text("srv-cpu-04"),
		ResourceSpecs:    text("cpu: 2 x AMD EPYC 9654; ip: 10.0.12.14"),
		ResourceLocation: text("Rack A2"),
		SiteID:           text("3b5d97ab-03fb-488c-b41e-11f9748c8434"),
		ResourceTypeName: text("Server"),
	}

	body, err := wire.Marshal(processor.describe(context.Background(), "EVENT_START", booking, 9002))
	if err != nil {
		t.Fatalf("could not build the payload: %v", err)
	}

	var members []string
	decoder := json.NewDecoder(bytes.NewReader(body))
	if _, err := decoder.Token(); err != nil { // opening brace
		t.Fatal(err)
	}
	for decoder.More() {
		name, err := decoder.Token()
		if err != nil {
			t.Fatal(err)
		}
		members = append(members, name.(string))
		var ignored json.RawMessage
		if err := decoder.Decode(&ignored); err != nil {
			t.Fatal(err)
		}
	}

	wanted := []string{
		"eventType", "timestamp", "eventId", "webhookId",
		"userId", "username", "email", "sshKeys",
		"operatingSystem", "imageUrl", "checksumUrl", "checksumType",
		"eventTitle", "eventDescription", "eventStart", "eventEnd", "customParameters",
		"resourceId", "resourceName", "resourceSpecs", "resourceLocation",
		"siteId", "siteName", "resourceType",
	}

	if len(members) != len(wanted) {
		t.Fatalf("payload has %d members, want %d:\n got %v\nwant %v",
			len(members), len(wanted), members, wanted)
	}
	for index, name := range wanted {
		if members[index] != name {
			t.Errorf("member %d is %q, want %q", index, members[index], name)
		}
	}
}

func TestAnUnknownOwnerLeavesMembersPresentAndNull(t *testing.T) {
	processor := &Processor{directory: emptyDirectory{}, logger: quiet()}

	booking := Booking{Identifier: 1, ResourceID: 2, KeycloakID: nil}
	body, err := wire.Marshal(processor.describe(context.Background(), "EVENT_END", booking, 1))
	if err != nil {
		t.Fatal(err)
	}

	var document map[string]json.RawMessage
	if err := json.Unmarshal(body, &document); err != nil {
		t.Fatal(err)
	}

	// Present and null, not absent. The event processor sets no inclusion rule, so Jackson
	// writes every member, and a receiver validating against that shape would refuse a body
	// with members missing.
	for _, name := range []string{"username", "email", "siteName", "customParameters"} {
		value, present := document[name]
		if !present {
			t.Errorf("%q is absent; Java writes it as null", name)
			continue
		}
		if string(value) != "null" {
			t.Errorf("%q is %s, want null", name, value)
		}
	}

	// An owner with no keys gets an empty array, never null, because the Java field is
	// initialised to an empty list before anything is looked up.
	if string(document["sshKeys"]) != "[]" {
		t.Errorf("sshKeys is %s, want []", document["sshKeys"])
	}
}

func TestInstantsAreWrittenWithTrailingZerosTrimmed(t *testing.T) {
	processor := &Processor{directory: emptyDirectory{}, logger: quiet()}

	booking := Booking{
		Identifier: 1,
		ResourceID: 2,
		Start:      time.Date(2026, 9, 20, 23, 23, 50, 653000000, time.UTC),
		End:        time.Date(2026, 9, 21, 3, 0, 0, 0, time.UTC),
	}
	body, err := wire.Marshal(processor.describe(context.Background(), "EVENT_START", booking, 1))
	if err != nil {
		t.Fatal(err)
	}

	var document map[string]any
	if err := json.Unmarshal(body, &document); err != nil {
		t.Fatal(err)
	}

	if got := document["eventStart"]; got != "2026-09-20T23:23:50.653Z" {
		t.Errorf("eventStart = %v, want 2026-09-20T23:23:50.653Z", got)
	}
	// A whole second carries no fraction at all, which is how Jackson writes it.
	if got := document["eventEnd"]; got != "2026-09-21T03:00:00Z" {
		t.Errorf("eventEnd = %v, want 2026-09-21T03:00:00Z", got)
	}
}
