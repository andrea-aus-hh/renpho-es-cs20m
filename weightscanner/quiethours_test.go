package main

import (
	"testing"
	"time"
)

func berlinTime(hour, minute int) time.Time {
	return time.Date(2026, 12, 31, hour, minute, 0, 0, displayLocation())
}

func TestQuietHoursContains(t *testing.T) {
	q, err := parseQuietHours("12:00-13:30, 18:00-08:00")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		hour, minute int
		quiet        bool
	}{
		{7, 59, true},   // overnight range, before its end
		{8, 0, false},   // end is exclusive
		{11, 59, false}, // between ranges
		{12, 0, true},   // start is inclusive
		{13, 29, true},
		{13, 30, false},
		{17, 59, false},
		{18, 0, true},
		{23, 30, true},
		{0, 0, true},
	}
	for _, c := range cases {
		if got := q.contains(berlinTime(c.hour, c.minute)); got != c.quiet {
			t.Errorf("%02d:%02d: quiet = %t, want %t", c.hour, c.minute, got, c.quiet)
		}
	}
}

func TestQuietHoursUseBerlinTime(t *testing.T) {
	q, _ := parseQuietHours("18:00-08:00")
	// 06:30 UTC is 07:30 in Berlin in winter: still quiet.
	if !q.contains(time.Date(2026, 12, 31, 6, 30, 0, 0, time.UTC)) {
		t.Error("06:30 UTC (07:30 Berlin) should be quiet")
	}
	// 07:30 UTC is 08:30 in Berlin: recording.
	if q.contains(time.Date(2026, 12, 31, 7, 30, 0, 0, time.UTC)) {
		t.Error("07:30 UTC (08:30 Berlin) should not be quiet")
	}
}

func TestEmptyQuietHoursNeverQuiet(t *testing.T) {
	q, err := parseQuietHours("")
	if err != nil {
		t.Fatal(err)
	}
	if q.contains(berlinTime(3, 0)) {
		t.Error("no quiet hours configured, but 03:00 was quiet")
	}
}

func TestParseQuietHoursRejectsBadInput(t *testing.T) {
	for _, s := range []string{"18:00", "18-08", "25:00-08:00", "08:00-08:00", "evening"} {
		if _, err := parseQuietHours(s); err == nil {
			t.Errorf("%q: expected an error", s)
		}
	}
}

func TestDefaultQuietHours(t *testing.T) {
	q, err := parseQuietHours(defaultQuietHours)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		hour  int
		quiet bool
	}{{4, true}, {5, false}, {10, false}, {11, true}, {23, true}} {
		if got := q.contains(berlinTime(c.hour, 0)); got != c.quiet {
			t.Errorf("%02d:00: quiet = %t, want %t", c.hour, got, c.quiet)
		}
	}
}
