// Package eventprocessor announces bookings that are starting, ending or cancelled.
//
// It replaces the separate Java service of the same name. That service mapped the same tables
// as the API with Hibernate set to update them, so either process could migrate the schema
// under the other; running the work here removes that, and leaves one service owning one
// database.
//
// The behaviour is the Java service's, including its defects, so that the change of language
// is not also a change of what the lab's machines are told to do. Where a defect is reproduced
// on purpose it is marked, with what it costs.
package eventprocessor

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/identity"
	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
	"github.com/netgroup-polito/prognose/backend/internal/webhook"
)

// How far ahead a start is announced, and how far back an end is. Both come from the Java
// service, where they are written into the code rather than configured.
const (
	startsWithin = 5 * time.Minute
	endedWithin  = 1 * time.Minute
)

// Directory is what the processor needs to know about people and sites. The Keycloak client
// satisfies it; a test can supply something simpler.
type Directory interface {
	Person(callContext context.Context, userID string) (identity.Person, bool)
	SiteByIdentifier(callContext context.Context, siteID string) (identity.Site, bool)
}

// Options are the ways a processor can differ from the Java service's behaviour.
type Options struct {
	// Observe sends every announcement and writes nothing: no booking is marked as announced
	// and no cancelled booking is removed. It is for a deployment reading a database that
	// another announcer is working on, which must be left to do its work undisturbed.
	//
	// Because nothing is marked, a booking stays eligible for as long as it is inside its
	// window, so each announcement is remembered in memory and sent once per process. A
	// restart inside a window announces again.
	Observe bool

	// Static, when set, is who announcements go to, and webhook_configs is not read.
	Static *webhook.StaticProvisioners
}

// Processor runs the three sweeps on a timer.
type Processor struct {
	store     *Store
	receivers receiverSource
	directory Directory
	client    *http.Client
	logger    *slog.Logger
	interval  time.Duration

	observe bool
	sent    map[announcement]bool
}

// announcement is one thing observe mode has already sent. The time is the booking's start or
// end, so a booking moved to a new time is announced again at the new one.
type announcement struct {
	eventType string
	booking   int64
	at        time.Time
}

func NewProcessor(pool postgres.Pool, directory Directory, logger *slog.Logger,
	interval time.Duration, options Options) *Processor {

	store := NewStore(pool)

	var receivers receiverSource = storedReceivers{store: store}
	if options.Static != nil {
		receivers = staticReceivers{provisioners: options.Static}
	}

	return &Processor{
		store:     store,
		receivers: receivers,
		directory: directory,
		// No timeout, matching the Java service's bare RestTemplate. A receiver that never
		// answers holds the sweep open for as long as it likes, which is worth knowing when
		// a poll seems to have stopped.
		client:   &http.Client{},
		logger:   logger,
		interval: interval,
		observe:  options.Observe,
		sent:     map[announcement]bool{},
	}
}

// Run sweeps until the context is cancelled.
//
// The three sweeps run one after another here. In Java they are three independent scheduled
// tasks sharing a pool of two threads, so two of them can overlap and there is no defined
// order. Running them in sequence removes a race the Java service has with itself — a
// cancellation being purged while a start is being announced for the same booking — without
// changing what any individual sweep does.
func (processor *Processor) Run(runContext context.Context) {
	ticker := time.NewTicker(processor.interval)
	defer ticker.Stop()

	processor.logger.Info("announcing bookings on a timer", "interval", processor.interval.String(),
		"observe", processor.observe)

	for {
		select {
		case <-runContext.Done():
			processor.logger.Info("stopped announcing bookings")
			return
		case <-ticker.C:
			processor.sweep(runContext)
		}
	}
}

func (processor *Processor) sweep(runContext context.Context) {
	processor.announceStarts(runContext)
	processor.announceEnds(runContext)
	processor.announceCancellations(runContext)
	processor.forgetPastAnnouncements(time.Now().UTC())
}

// firstTime reports whether observe mode has not yet sent this announcement, and remembers
// that it now has.
func (processor *Processor) firstTime(eventType string, booking Booking, at time.Time) bool {
	key := announcement{eventType: eventType, booking: booking.Identifier, at: at}
	if processor.sent[key] {
		return false
	}
	processor.sent[key] = true
	return true
}

// forgetPastAnnouncements drops starts and ends that are behind both windows, so the memory
// observe mode keeps does not grow for as long as the process runs. Cancellations are kept:
// they have no time, and the booking stays soft-deleted until another announcer removes it.
func (processor *Processor) forgetPastAnnouncements(now time.Time) {
	horizon := now.Add(-2 * endedWithin)
	for key := range processor.sent {
		if key.eventType != "EVENT_DELETED" && key.at.Before(horizon) {
			delete(processor.sent, key)
		}
	}
}

// announceStarts tells the receivers about bookings about to begin.
func (processor *Processor) announceStarts(runContext context.Context) {
	// One instant for the whole sweep, written into every row it touches, as in Java.
	now := time.Now().UTC()

	bookings, err := processor.store.StartingBetween(runContext, now, now.Add(startsWithin),
		processor.observe)
	if err != nil {
		processor.logger.Error("could not look for bookings about to start",
			"error.message", err.Error())
		return
	}

	for _, booking := range bookings {
		if processor.observe {
			if processor.firstTime("EVENT_START", booking, booking.Start) {
				processor.announce(runContext, "EVENT_START", booking)
			}
			continue
		}

		processor.announce(runContext, "EVENT_START", booking)

		// After the delivery, as in Java, and unconditionally: a refused delivery leaves the
		// booking marked announced just the same, so a machine that was never provisioned is
		// indistinguishable from one that was.
		if err := processor.store.MarkStartAnnounced(runContext, booking.Identifier, now); err != nil {
			processor.logger.Error("announced a start but could not record it",
				"booking.id", booking.Identifier, "error.message", err.Error())
		}
	}
}

// announceEnds tells the receivers about bookings that have just finished.
func (processor *Processor) announceEnds(runContext context.Context) {
	now := time.Now().UTC()

	bookings, err := processor.store.EndingBetween(runContext, now.Add(-endedWithin), now,
		processor.observe)
	if err != nil {
		processor.logger.Error("could not look for bookings that have ended",
			"error.message", err.Error())
		return
	}

	// The window is one minute wide and the interval is a minute by default, so a sweep that
	// runs late misses ends entirely, silently and for good. Reproduced; the fix is a wider
	// window or a claim on the row, not a different loop.
	for _, booking := range bookings {
		if processor.observe {
			if processor.firstTime("EVENT_END", booking, booking.End) {
				processor.announce(runContext, "EVENT_END", booking)
			}
			continue
		}

		processor.announce(runContext, "EVENT_END", booking)

		if err := processor.store.MarkEndAnnounced(runContext, booking.Identifier, now); err != nil {
			processor.logger.Error("announced an end but could not record it",
				"booking.id", booking.Identifier, "error.message", err.Error())
		}
	}
}

// announceCancellations tells the receivers about bookings the API has soft-deleted, and then
// removes them.
//
// There is no window and no flag: every soft-deleted row is announced on every sweep until it
// is gone. The announcement goes out before the row is removed, because the query that chooses
// receivers joins the events table and would find nothing afterwards.
func (processor *Processor) announceCancellations(runContext context.Context) {
	bookings, err := processor.store.Cancelled(runContext)
	if err != nil {
		processor.logger.Error("could not look for cancelled bookings",
			"error.message", err.Error())
		return
	}

	for _, booking := range bookings {
		// Seen only if this sweep comes before the other announcer's purge, so observe mode
		// misses some cancellations.
		if processor.observe {
			if processor.firstTime("EVENT_DELETED", booking, time.Time{}) {
				processor.announce(runContext, "EVENT_DELETED", booking)
			}
			continue
		}

		processor.announce(runContext, "EVENT_DELETED", booking)

		// Only if the announcement got as far as being attempted. If the row survives, the
		// next sweep tries again — which is why a receiver that is down delays a purge rather
		// than losing it.
		if err := processor.store.Purge(runContext, booking.Identifier); err != nil {
			processor.logger.Error("announced a cancellation but could not purge the booking",
				"booking.id", booking.Identifier, "error.message", err.Error())
		}
	}
}
