package awx_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jvzantvoort/awxlog/internal/awx"
	"github.com/jvzantvoort/awxlog/internal/awx/fake"
)

func client(t *testing.T, s *fake.Server, sleep awx.Sleeper) *awx.Client {
	t.Helper()
	cfg := cfgFor(s)
	cfg.InsecureSkipVerify = true
	c, err := awx.New(cfg, awx.Options{Sleep: sleep})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Detect(context.Background()); err != nil {
		t.Fatal(err)
	}
	return c
}

func eventsRun() *fake.Run {
	evs := make([]map[string]any, 450)
	for i := range evs {
		evs[i] = map[string]any{"counter": i + 1, "event": "runner_on_ok"}
	}
	return &fake.Run{ID: 1, Type: "job", Name: "j", Status: "successful", Events: evs}
}

func TestRetry503ThenSuccess(t *testing.T) {
	s := server(t, fake.Options{})
	s.Add(eventsRun())
	c := client(t, s, noSleep)
	s.FailNext("jobs/1/", http.StatusServiceUnavailable, 3)
	if _, _, err := c.GetRun(context.Background(), "job", 1); err != nil {
		t.Fatalf("3 failures with 3 retries should succeed: %v", err)
	}
	s.FailNext("jobs/1/", http.StatusServiceUnavailable, 4)
	if _, _, err := c.GetRun(context.Background(), "job", 1); err == nil {
		t.Fatal("4 failures must exhaust 3 retries")
	}
}

func TestRetryAfterHonoured(t *testing.T) {
	s := server(t, fake.Options{})
	s.Add(eventsRun())
	var waits []time.Duration
	c := client(t, s, func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil })
	s.RetryAfter("jobs/1/", 7)
	if _, _, err := c.GetRun(context.Background(), "job", 1); err != nil {
		t.Fatal(err)
	}
	if len(waits) != 1 || waits[0] != 7*time.Second {
		t.Errorf("waits = %v, want [7s]", waits)
	}
}

func TestNoRetryOn404And401(t *testing.T) {
	s := server(t, fake.Options{})
	c := client(t, s, noSleep)
	s.ResetHits()
	if _, _, err := c.GetRun(context.Background(), "job", 99); !awx.IsNotFound(err) {
		t.Fatalf("want 404, got %v", err)
	}
	if h := s.Hits("jobs/99/"); h != 1 {
		t.Errorf("404 must not be retried, hits=%d", h)
	}
	s.FailNext("jobs/99/", http.StatusUnauthorized, 1)
	s.ResetHits()
	_, _, _ = c.GetRun(context.Background(), "job", 99)
	if h := s.Hits("jobs/99/"); h != 1 {
		t.Errorf("401 must not be retried, hits=%d", h)
	}
}

// Dropped connections mid-body are retried; a stream that keeps failing resumes from counter__gt.
func TestEventsDropAndResume(t *testing.T) {
	s := server(t, fake.Options{})
	s.Add(eventsRun())
	c := client(t, s, noSleep)
	s.DropConnection("jobs/1/job_events/", 2)
	var got []int
	err := c.StreamEvents(context.Background(), "job", 1, 0, func(_ json.RawMessage, ev awx.Event) error {
		got = append(got, ev.Counter)
		return nil
	})
	if err != nil || len(got) != 450 {
		t.Fatalf("got %d events, err %v", len(got), err)
	}
	for i, c := range got {
		if c != i+1 {
			t.Fatalf("events out of order/duplicated at %d: %d", i, c)
		}
	}

	// exhaust retries on page 2 once -> resume from counter 200 without duplicates
	s.ResetHits()
	calls := 0
	got = got[:0]
	err = c.StreamEvents(context.Background(), "job", 1, 0, func(_ json.RawMessage, ev awx.Event) error {
		got = append(got, ev.Counter)
		calls++
		if calls == 200 {
			s.FailNext("jobs/1/job_events/", http.StatusBadGateway, 4)
		}
		return nil
	})
	if err != nil || len(got) != 450 || got[200] != 201 {
		t.Fatalf("resume: %d events (err %v)", len(got), err)
	}
}

func TestGetUnifiedJob(t *testing.T) {
	s := server(t, fake.Options{})
	s.Add(eventsRun())
	c := client(t, s, noSleep)
	j, err := c.GetUnifiedJob(context.Background(), 1)
	if err != nil || j.Type != "job" {
		t.Fatalf("%+v %v", j, err)
	}
	if _, err := c.GetUnifiedJob(context.Background(), 2); !awx.IsNotFound(err) {
		t.Errorf("want not found, got %v", err)
	}
}
