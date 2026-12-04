package timeparse

import (
	"testing"
	"time"
)

func TestParseWindow(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	ams, _ := time.LoadLocation("Europe/Amsterdam")
	cases := []struct {
		since, until string
		wantSince    time.Time
		wantUntil    time.Time
	}{
		{"", "", now.Add(-7 * 24 * time.Hour), now},
		{"7d", "", now.Add(-7 * 24 * time.Hour), now},
		{"2w", "", now.Add(-14 * 24 * time.Hour), now},
		{"36h", "", now.Add(-36 * time.Hour), now},
		{"90m", "", now.Add(-90 * time.Minute), now},
		{"1d", "2026-12-02T00:00:00Z", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)},
		{"2026-12-01", "", time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC), now},
		{"2026-12-01 10:30", "", time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC), now},
		{"2026-12-01T10:00:00+02:00", "", time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC), now},
	}
	for _, c := range cases {
		w, err := parseWindow(c.since, c.until, now, ams)
		if err != nil {
			t.Errorf("%q/%q: %v", c.since, c.until, err)
			continue
		}
		if !w.Since.Equal(c.wantSince) || !w.Until.Equal(c.wantUntil) {
			t.Errorf("%q/%q: got [%s,%s) want [%s,%s)", c.since, c.until, w.Since, w.Until, c.wantSince, c.wantUntil)
		}
		if w.Since.Location() != time.UTC || w.Until.Location() != time.UTC {
			t.Errorf("window must be UTC")
		}
	}
}

func TestParseWindowErrors(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	for _, c := range [][2]string{{"yesterday", ""}, {"", "soon"}, {"2026-12-05", ""}, {"2026-12-01", "2026-12-01"}} {
		if _, err := ParseWindow(c[0], c[1], now); err == nil {
			t.Errorf("%v: want error", c)
		}
	}
}
