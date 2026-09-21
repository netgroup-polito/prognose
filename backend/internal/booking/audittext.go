package booking

import (
	"github.com/netgroup-polito/prognose/backend/internal/platform/javatext"
)

// describeForAudit reproduces Event.toString, which the Java service writes into the
// details of an update entry.
func describeForAudit(booked Booking, stored StoredDetail) string {
	return "Event{" +
		"id=" + javatext.Identifier(booked.Identifier) +
		", title='" + javatext.Text(booked.Title) + "'" +
		", start=" + javatext.Moment(booked.Start) +
		", end=" + javatext.Moment(booked.End) +
		", resourceId=" + javatext.Identifier(booked.ResourceID) +
		", keycloakId='" + javatext.Text(booked.KeycloakID) + "'" +
		", deleted=" + javatext.Flag(stored.Deleted) +
		", startNotifiedAt=" + javatext.MomentOrNull(stored.StartNotifiedAt) +
		", endNotifiedAt=" + javatext.MomentOrNull(stored.EndNotifiedAt) +
		", operatingSystem='" + javatext.Text(stored.Provisioning.OperatingSystem) + "'" +
		", imageUrl='" + javatext.Text(stored.Provisioning.ImageURL) + "'" +
		", checksumUrl='" + javatext.Text(stored.Provisioning.ChecksumURL) + "'" +
		", checksumType='" + javatext.Text(stored.Provisioning.ChecksumType) + "'" +
		"}"
}
