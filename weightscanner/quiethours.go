package main

import (
	"fmt"
	"strings"
	"time"
)

// quietHours are daily time ranges (Europe/Berlin) during which the scale is ignored:
// readings are dropped on arrival, so nothing is logged, stored or sent.
type quietHours []timeRange

// timeRange is [start, end) in minutes since midnight. If end < start it wraps past midnight.
type timeRange struct{ start, end int }

// parseQuietHours reads e.g. "18:00-08:00" or "12:00-13:00,18:00-08:00". Empty means never quiet.
func parseQuietHours(s string) (quietHours, error) {
	var q quietHours
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		from, to, ok := strings.Cut(part, "-")
		if !ok {
			return nil, fmt.Errorf("quiet hours %q: expected HH:MM-HH:MM", part)
		}
		start, err := parseClock(from)
		if err != nil {
			return nil, fmt.Errorf("quiet hours %q: %w", part, err)
		}
		end, err := parseClock(to)
		if err != nil {
			return nil, fmt.Errorf("quiet hours %q: %w", part, err)
		}
		if start == end {
			return nil, fmt.Errorf("quiet hours %q: start and end are the same", part)
		}
		q = append(q, timeRange{start, end})
	}
	return q, nil
}

func parseClock(s string) (int, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, fmt.Errorf("%q is not a time like 08:00", s)
	}
	return t.Hour()*60 + t.Minute(), nil
}

func (q quietHours) contains(t time.Time) bool {
	local := t.In(displayLocation())
	m := local.Hour()*60 + local.Minute()
	for _, r := range q {
		if r.start < r.end && m >= r.start && m < r.end {
			return true
		}
		if r.start > r.end && (m >= r.start || m < r.end) {
			return true
		}
	}
	return false
}

func (q quietHours) String() string {
	if len(q) == 0 {
		return "none"
	}
	parts := make([]string, len(q))
	for i, r := range q {
		parts[i] = fmt.Sprintf("%02d:%02d-%02d:%02d", r.start/60, r.start%60, r.end/60, r.end%60)
	}
	return strings.Join(parts, ", ")
}
