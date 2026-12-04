package awx

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

// maxBackoff caps a single wait (R5).
const maxBackoff = 30 * time.Second

// Sleeper waits for d or until ctx is done. Injectable for tests.
type Sleeper func(ctx context.Context, d time.Duration) error

func realSleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// retryableStatus lists statuses that are retried (R5).
func retryableStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// retryableErr reports whether a transport error is worth retrying.
func retryableErr(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil {
		return false
	}
	if IsTLS(err) || errors.Is(err, context.Canceled) {
		return false
	}
	var ae *APIError
	if errors.As(err, &ae) {
		return retryableStatus(ae.Status)
	}
	return true // network errors, unexpected EOF, timeouts
}

// backoff returns the full-jitter delay for attempt n (0-based).
func backoff(base time.Duration, n int) time.Duration {
	d := base << min(n, 20)
	if d <= 0 || d > maxBackoff {
		d = maxBackoff
	}
	return time.Duration(rand.Int64N(int64(d)) + 1) //nolint:gosec // jitter, not crypto
}

// retryAfter parses a Retry-After header in seconds.
func retryAfter(h http.Header) (time.Duration, bool) {
	v := h.Get("Retry-After")
	if v == "" {
		return 0, false
	}
	if s, err := strconv.Atoi(v); err == nil && s >= 0 {
		d := time.Duration(s) * time.Second
		return min(d, maxBackoff), true
	}
	if t, err := http.ParseTime(v); err == nil {
		return min(max(time.Until(t), 0), maxBackoff), true
	}
	return 0, false
}

// withRetry runs fn until it succeeds, fails permanently or retries run out.
// fn returns an optional server-requested wait (Retry-After).
func (c *Client) withRetry(ctx context.Context, what string, fn func() (time.Duration, error)) error {
	var err error
	for attempt := 0; ; attempt++ {
		var wait time.Duration
		wait, err = fn()
		if err == nil || !retryableErr(ctx, err) || attempt >= c.retries {
			return err
		}
		if wait <= 0 {
			wait = backoff(c.retryWait, attempt)
		}
		c.log.Warn("request failed, retrying", "server", c.Name, "what", what, "attempt", attempt+1, "of", c.retries, "wait", wait.String(), "error", err.Error())
		if serr := c.sleep(ctx, wait); serr != nil {
			return err
		}
	}
}
