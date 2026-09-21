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

// Processor runs the three sweeps on a timer.
type Processor struct {
	store     *Store
	directory Directory
	receivers *http.Client
	logger    *slog.Logger
	interval  time.Duration
}

func NewProcessor(pool postgres.Pool, directory Directory, logger *slog.Logger,
	interval time.Duration) *Processor {

	return &Processor{
		store:     NewStore(pool),
		directory: directory,
		// No timeout, matching the Java service's bare RestTemplate. A receiver that never
		// answers holds the sweep open for as long as it likes, which is worth knowing when
		// a poll seems to have stopped.
		receivers: &http.Client{},
		logger:    logger,
		interval:  interval,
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

	processor.logger.Info("announcing bookings on a timer", "interval", processor.interval.String())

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
}

// announceStarts tells the receivers about bookings about to begin.
func (processor *Processor) announceStarts(runContext context.Context) {
	// One instant for the whole sweep, written into every row it touches, as in Java.
	now := time.Now().UTC()

	bookings, err := processor.store.StartingBetween(runContext, now, now.Add(startsWithin))
	if err != nil {
		processor.logger.Error("could not look for bookings about to start",
			"error.message", err.Error())
		return
	}

	for _, booking := range bookings {
		processor.announce(runContext, "EVENT_START", booking)

		// After the delivery, as in Java, and unconditionally: a refused delivery leaves the
		// booking marked announced just the same, so a machine that was never provisioned is
		// indistinguishable from one that was. backend-next-steps.md section 1 covers it.
		if err := processor.store.MarkStartAnnounced(runContext, booking.Identifier, now); err != nil {
			processor.logger.Error("announced a start but could not record it",
				"booking.id", booking.Identifier, "error.message", err.Error())
		}
	}
}

// announceEnds tells the receivers about bookings that have just finished.
func (processor *Processor) announceEnds(runContext context.Context) {
	now := time.Now().UTC()

	bookings, err := processor.store.EndingBetween(runContext, now.Add(-endedWithin), now)
	if err != nil {
		processor.logger.Error("could not look for bookings that have ended",
			"error.message", err.Error())
		return
	}

	// The window is one minute wide and the interval is a minute by default, so a sweep that
	// runs late misses ends entirely, silently and for good. Reproduced; the fix is a wider
	// window or a claim on the row, not a different loop.
	for _, booking := range bookings {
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
