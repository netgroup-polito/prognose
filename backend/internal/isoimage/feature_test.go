package isoimage_test

import (
	"testing"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/isoimage"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

func textOf(value string) *string { return &value }

func TestAFavouriteIsWrittenTheWayJacksonWritesTheEntity(t *testing.T) {
	wholeSecond := time.Date(2026, time.September, 18, 11, 40, 52, 0, time.UTC)
	withFraction := time.Date(2026, time.September, 18, 11, 40, 52, 188000000, time.UTC)

	recorded := map[string]time.Time{
		`{"id":9001,"userId":"jsmith-id","alias":"a","imageUrl":"https://example.org/a.qcow2","checksumUrl":"https://example.org/a.sha256","createdAt":"2026-09-18T11:40:52"}`:     wholeSecond,
		`{"id":9001,"userId":"jsmith-id","alias":"a","imageUrl":"https://example.org/a.qcow2","checksumUrl":"https://example.org/a.sha256","createdAt":"2026-09-18T11:40:52.188"}`: withFraction,
	}

	for expected, createdAt := range recorded {
		favourite := isoimage.Favourite{
			Identifier:  9001,
			UserID:      textOf("jsmith-id"),
			Alias:       textOf("a"),
			ImageURL:    textOf("https://example.org/a.qcow2"),
			ChecksumURL: textOf("https://example.org/a.sha256"),
			CreatedAt:   &createdAt,
		}

		body, err := wire.Marshal(isoimage.DescribeFavourite(favourite))
		if err != nil {
			t.Fatalf("marshalling failed: %v", err)
		}
		if string(body) != expected {
			t.Fatalf("got  %s\nwant %s", body, expected)
		}
	}
}
