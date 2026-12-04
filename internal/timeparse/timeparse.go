// Package timeparse parses --since/--until values (R13).
package timeparse

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultSince is the default look-back window (FR-009c).
const DefaultSince = "7d"

// Window is a half-open UTC interval [Since, Until).
type Window struct {
	Since time.Time
	Until time.Time
}

var relRe = regexp.MustCompile(`^(\d+)\s*(w|d|h|m|s)$`)

// Duration parses relative durations like 7d, 2w, 36h, 90m, 30s.
func Duration(s string) (time.Duration, bool) {
	m := relRe.FindStringSubmatch(strings.TrimSpace(strings.ToLower(s)))
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	unit := map[string]time.Duration{"w": 7 * 24 * time.Hour, "d": 24 * time.Hour, "h": time.Hour, "m": time.Minute, "s": time.Second}[m[2]]
	return time.Duration(n) * unit, true
}

// Absolute parses RFC 3339, "YYYY-MM-DD" or "YYYY-MM-DD HH:MM" (local time).
func Absolute(s string, loc *time.Location) (time.Time, error) {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC(), nil
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid time %q: use RFC 3339, YYYY-MM-DD, \"YYYY-MM-DD HH:MM\" or a duration like 7d, 36h, 2w", s)
}

// ParseWindow resolves since/until relative to now. Empty until = now; empty
// since = DefaultSince before until. A duration in since counts back from
// until; a duration in until counts back from now.
func ParseWindow(since, until string, now time.Time) (Window, error) {
	return parseWindow(since, until, now, time.Local)
}

func parseWindow(since, until string, now time.Time, loc *time.Location) (Window, error) {
	var w Window
	now = now.UTC()
	switch {
	case strings.TrimSpace(until) == "":
		w.Until = now
	default:
		if d, ok := Duration(until); ok {
			w.Until = now.Add(-d)
		} else {
			t, err := Absolute(until, loc)
			if err != nil {
				return w, fmt.Errorf("--until: %w", err)
			}
			w.Until = t
		}
	}
	if strings.TrimSpace(since) == "" {
		since = DefaultSince
	}
	if d, ok := Duration(since); ok {
		w.Since = w.Until.Add(-d)
	} else {
		t, err := Absolute(since, loc)
		if err != nil {
			return w, fmt.Errorf("--since: %w", err)
		}
		w.Since = t
	}
	if !w.Since.Before(w.Until) {
		return w, fmt.Errorf("--since (%s) must be before --until (%s)", w.Since.Format(time.RFC3339), w.Until.Format(time.RFC3339))
	}
	return w, nil
}
