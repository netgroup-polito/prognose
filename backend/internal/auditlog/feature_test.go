package auditlog_test

import (
	"strings"
	"testing"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

func textOf(value string) *string { return &value }

func shortDetailsOf(t *testing.T, details string) string {
	t.Helper()

	response := auditlog.Describe(auditlog.Entry{Identifier: 1, Details: textOf(details)})
	if response.ShortDetails == nil {
		t.Fatal("expected shortened details")
	}
	return *response.ShortDetails
}

func TestDetailsShorterThanTheLimitAreLeftAlone(t *testing.T) {
	details := "Admin created resource srv-gpu-01"

	if shortened := shortDetailsOf(t, details); shortened != details {
		t.Fatalf("got %q, want the text unchanged", shortened)
	}
}

func TestLongDetailsAreCutAtFortySevenCharactersWithAnEllipsis(t *testing.T) {
	details := "Admin 3b2382f0-2d67-4a16-9e5a-08d1f112432eupdated resource status to: UNAVAILABLE"

	shortened := shortDetailsOf(t, details)

	if shortened != "Admin 3b2382f0-2d67-4a16-9e5a-08d1f112432eupdat..." {
		t.Fatalf("got %q", shortened)
	}
	if len(shortened) != 50 {
		t.Fatalf("got %d characters, want 50", len(shortened))
	}
}

func TestDetailsAreCountedTheWayJavaCountsThem(t *testing.T) {
	// Java counts UTF-16 code units. These fifty accented characters are one code unit
	// each, so the text is at the limit and must be left alone, even though it is a
	// hundred bytes long.
	details := strings.Repeat("è", 50)

	response := auditlog.Describe(auditlog.Entry{Identifier: 1, Details: textOf(details)})

	if *response.ShortDetails != details {
		t.Fatalf("a text of fifty characters was shortened to %q", *response.ShortDetails)
	}

	longer := strings.Repeat("è", 60)
	shortened := shortDetailsOf(t, longer)
	if shortened != strings.Repeat("è", 47)+"..." {
		t.Fatalf("got %q", shortened)
	}
}

func TestAnEntryIsWrittenInTheJavaMemberOrderWithShortDetailsLast(t *testing.T) {
	body, err := wire.Marshal(auditlog.Describe(auditlog.Entry{
		Identifier: 84,
		SiteName:   textOf("polito"),
		LogType:    textOf("ADMIN"),
		EntityType: textOf("RESOURCE"),
		Action:     textOf("UPDATE"),
		EntityID:   textOf("36"),
		Details:    textOf("Admin updated resource"),
		Severity:   textOf("INFO"),
	}))
	if err != nil {
		t.Fatalf("marshalling failed: %v", err)
	}

	expected := `{"id":84,"siteName":"polito","logType":"ADMIN","entityType":"RESOURCE",` +
		`"action":"UPDATE","entityId":"36","details":"Admin updated resource",` +
		`"severity":"INFO","shortDetails":"Admin updated resource"}`
	if string(body) != expected {
		t.Fatalf("got  %s\nwant %s", body, expected)
	}
}
