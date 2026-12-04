package awx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strconv"
)

func runPath(kind string, id int) (string, error) {
	ki, ok := kinds[kind]
	if !ok {
		return "", fmt.Errorf("unsupported job kind %q", kind)
	}
	return fmt.Sprintf("%s/%d/", ki.collection, id), nil
}

// GetRun fetches the details of any unified job kind; raw is the full response.
func (c *Client) GetRun(ctx context.Context, kind string, id int) (UnifiedJob, json.RawMessage, error) {
	var j UnifiedJob
	p, err := runPath(kind, id)
	if err != nil {
		return j, nil, err
	}
	raw, err := c.GetJSON(ctx, p, nil, &j)
	if err == nil && j.Type == "" {
		j.Type = kind
	}
	return j, raw, err
}

// GetUnifiedJob looks up a run of unknown kind by id.
func (c *Client) GetUnifiedJob(ctx context.Context, id int) (UnifiedJob, error) {
	var found UnifiedJob
	ok := false
	err := Paginate(ctx, c, "unified_jobs/", url.Values{"id": {strconv.Itoa(id)}}, func(_ json.RawMessage, j UnifiedJob) error {
		found, ok = j, true
		return ErrStop
	})
	if err == nil && !ok {
		err = &APIError{Server: c.Name, Status: 404, Path: fmt.Sprintf("unified_jobs/?id=%d", id)}
	}
	return found, err
}

// StreamStdout opens the complete plain-text output (format=txt_download, R6).
func (c *Client) StreamStdout(ctx context.Context, kind string, id int) (io.ReadCloser, error) {
	p, err := runPath(kind, id)
	if err != nil {
		return nil, err
	}
	return c.GetStream(ctx, p+"stdout/", url.Values{"format": {"txt_download"}})
}

// HostSummaries returns the per-host results of a playbook job.
func (c *Client) HostSummaries(ctx context.Context, kind string, id int) ([]HostSummary, []json.RawMessage, error) {
	if !HasHostSummaries(kind) {
		return nil, nil, nil
	}
	p, _ := runPath(kind, id)
	var out []HostSummary
	var raws []json.RawMessage
	err := Paginate(ctx, c, p+"job_host_summaries/", nil, func(raw json.RawMessage, h HostSummary) error {
		out = append(out, h)
		raws = append(raws, raw)
		return nil
	})
	return out, raws, err
}

// MaxEventResumes bounds how often StreamEvents restarts after a failure.
const MaxEventResumes = 3

// StreamEvents calls fn for every event with counter > after, ordered by
// counter. On a failure after retries it resumes from the last delivered
// counter (counter__gt), up to MaxEventResumes times (R6, US4).
func (c *Client) StreamEvents(ctx context.Context, kind string, id, after int, fn func(raw json.RawMessage, ev Event) error) error {
	ki, ok := kinds[kind]
	if !ok || ki.events == "" {
		return nil
	}
	p, _ := runPath(kind, id)
	last := after
	var cbErr error
	for resume := 0; ; resume++ {
		q := url.Values{"order_by": {"counter"}}
		if last > 0 {
			q.Set("counter__gt", strconv.Itoa(last))
		}
		err := Paginate(ctx, c, p+ki.events+"/", q, func(raw json.RawMessage, ev Event) error {
			if ev.Counter <= last && ev.Counter != 0 {
				return nil // duplicate after a resume
			}
			if err := fn(raw, ev); err != nil {
				cbErr = err
				return err
			}
			if ev.Counter > last {
				last = ev.Counter
			}
			return nil
		})
		if err == nil || cbErr != nil || ctx.Err() != nil || resume >= MaxEventResumes || !retryableErr(ctx, err) {
			if cbErr != nil {
				return cbErr
			}
			return err
		}
		c.log.Warn("event stream interrupted, resuming", "server", c.Name, "id", id, "after_counter", last, "error", err.Error())
	}
}
