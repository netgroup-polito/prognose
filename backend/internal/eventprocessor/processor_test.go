package eventprocessor

import (
	"testing"
	"time"
)

// The two windows are the whole of the sweeps' scheduling behaviour, and both carry a defect
// that is reproduced rather than fixed. These tests pin the arithmetic so that a later change
// to either is a deliberate one.

func TestTheStartWindowLooksForwardOnly(t *testing.T) {
	now := time.Date(2026, 9, 21, 12, 0, 0, 0, time.UTC)
	from, until := now, now.Add(startsWithin)

	cases := []struct {
		name    string
		start   time.Time
		matched bool
	}{
		{"starting in a minute", now.Add(time.Minute), true},
		{"starting exactly now", now, true},
		{"starting exactly at the far edge", now.Add(5 * time.Minute), true},
		{"starting in six minutes", now.Add(6 * time.Minute), false},
		// The defect: the window starts at now, so a booking created after its own start
		// time has passed is never announced, silently and for ever. Fixing it means moving
		// this bound backwards, which is backend-next-steps.md section 6.
		{"started a second ago", now.Add(-time.Second), false},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			matched := !testCase.start.Before(from) && !testCase.start.After(until)
			if matched != testCase.matched {
				t.Errorf("start %v matched = %v, want %v", testCase.start, matched, testCase.matched)
			}
		})
	}
}

func TestTheEndWindowLooksBackOneMinuteOnly(t *testing.T) {
	now := time.Date(2026, 9, 21, 12, 0, 0, 0, time.UTC)
	from, until := now.Add(-endedWithin), now

	cases := []struct {
		name    string
		end     time.Time
		matched bool
	}{
		{"ended thirty seconds ago", now.Add(-30 * time.Second), true},
		{"ending exactly now", now, true},
		{"ended exactly a minute ago", now.Add(-time.Minute), true},
		// The defect: the window is one minute and the sweep runs once a minute, so a sweep
		// that is even slightly late loses ends entirely, with nothing logged.
		{"ended seventy seconds ago", now.Add(-70 * time.Second), false},
		{"ending in the future", now.Add(time.Second), false},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			matched := !testCase.end.Before(from) && !testCase.end.After(until)
			if matched != testCase.matched {
				t.Errorf("end %v matched = %v, want %v", testCase.end, matched, testCase.matched)
			}
		})
	}
}

func TestTheWindowsAreTheOnesTheJavaServiceUsed(t *testing.T) {
	if startsWithin != 5*time.Minute {
		t.Errorf("startsWithin = %v, want 5m", startsWithin)
	}
	if endedWithin != time.Minute {
		t.Errorf("endedWithin = %v, want 1m", endedWithin)
	}
}
