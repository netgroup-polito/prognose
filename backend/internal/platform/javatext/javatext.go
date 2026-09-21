// Package javatext writes values the way Java writes them inside a string. The audit log
// keeps the result of calling toString on an entity, so those entries are only identical
// if the text is built the same way.
package javatext

import (
	"strconv"
	"strings"
	"time"
)

// Identifier writes a number the way Java writes a Long inside a string.
func Identifier(value int64) string {
	return strconv.FormatInt(value, 10)
}

// Text writes an optional string the way Java concatenation does, which turns an absent
// value into the four letters of null rather than into nothing.
func Text(value *string) string {
	if value == nil {
		return "null"
	}
	return *value
}

// Flag writes a boolean as Java writes one.
func Flag(value bool) string {
	return strconv.FormatBool(value)
}

// Moment writes an instant the way ZonedDateTime.toString does: the seconds are left out
// when they are zero, the fraction is trimmed of trailing zeros, and the zone follows the
// offset in brackets.
func Moment(instant time.Time) string {
	instant = instant.UTC()

	written := instant.Format("2006-01-02T15:04")
	if instant.Second() != 0 || instant.Nanosecond() != 0 {
		written += instant.Format(":05")
	}
	if instant.Nanosecond() != 0 {
		written += "." + strings.TrimRight(instant.Format(".000000000")[1:], "0")
	}

	return written + "Z[UTC]"
}

// MomentOrNull writes an optional instant, or the four letters of null.
func MomentOrNull(instant *time.Time) string {
	if instant == nil {
		return "null"
	}
	return Moment(*instant)
}

// Offset writes an instant the way ISO_OFFSET_DATE_TIME does, which is Moment without the
// zone in brackets.
func Offset(instant time.Time) string {
	return strings.TrimSuffix(Moment(instant), "[UTC]")
}

// Number writes an optional number, or the four letters of null.
func Number(value *int64) string {
	if value == nil {
		return "null"
	}
	return Identifier(*value)
}
