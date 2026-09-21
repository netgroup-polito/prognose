package wire

import (
	"fmt"
	"strings"
	"time"
)

const javaInstantLayout = "2006-01-02T15:04:05.000"

// UTCMilliseconds is an instant that reads and writes JSON the way the Java backend
// handles ZonedDateTime: always converted to UTC and always with exactly three
// fractional digits, for example 2026-09-17T07:00:00.000Z.
type UTCMilliseconds struct {
	time.Time
}

// NewUTCMilliseconds converts an instant into the wire representation, moving it to UTC.
func NewUTCMilliseconds(instant time.Time) UTCMilliseconds {
	return UTCMilliseconds{Time: instant.UTC()}
}

// MarshalJSON writes the instant as a quoted UTC timestamp with millisecond precision.
func (instant UTCMilliseconds) MarshalJSON() ([]byte, error) {
	formatted := instant.Time.UTC().Format(javaInstantLayout)
	return []byte(`"` + formatted + `Z"`), nil
}

// UnmarshalJSON accepts any ISO-8601 instant the Java backend accepts, with or without
// a zone offset, and stores it as UTC.
func (instant *UTCMilliseconds) UnmarshalJSON(rawValue []byte) error {
	text := strings.Trim(string(rawValue), `"`)
	if text == "null" || text == "" {
		return nil
	}

	parsed, err := ParseInstant(text)
	if err != nil {
		return InstantParseFailure{Text: text}
	}

	instant.Time = parsed
	return nil
}

// InstantParseFailure reports a value that was meant to be an instant but could not be
// read as one. It carries the text so that the answer can name it, as Java's does.
type InstantParseFailure struct {
	Text string
}

func (failure InstantParseFailure) Error() string {
	return "cannot read " + failure.Text + " as an instant"
}

// ParseInstant reads an ISO-8601 instant, as Spring does for request bodies and query
// parameters, and returns it in UTC. A value without a zone is read as UTC.
func ParseInstant(text string) (time.Time, error) {
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04",
	}

	for _, layout := range layouts {
		parsed, err := time.Parse(layout, text)
		if err == nil {
			return parsed.UTC(), nil
		}
	}

	return time.Time{}, fmt.Errorf("cannot read %q as an instant", text)
}

// EntityMoment is an instant written the way Jackson writes one on an entity, where no
// pattern is declared: ISO-8601 in UTC, with the fraction of a second trimmed of trailing
// zeros and left out entirely when it is zero. The endpoints that serialise stored
// entities rather than a payload use this, so 10:02:00.250 is written as 10:02:00.25Z and
// 10:00:00.000 as 10:00:00Z.
type EntityMoment struct {
	time.Time
}

// NewEntityMoment converts an instant into the entity representation, moving it to UTC.
func NewEntityMoment(instant time.Time) EntityMoment {
	return EntityMoment{Time: instant.UTC()}
}

// MarshalJSON writes the instant as a quoted UTC timestamp with a trimmed fraction.
func (moment EntityMoment) MarshalJSON() ([]byte, error) {
	instant := moment.Time.UTC()

	formatted := instant.Format("2006-01-02T15:04:05")
	if nanoseconds := instant.Nanosecond(); nanoseconds != 0 {
		formatted += "." + strings.TrimRight(fmt.Sprintf("%09d", nanoseconds), "0")
	}

	return []byte(`"` + formatted + `Z"`), nil
}
