package fetch

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/jvzantvoort/awxlog/internal/awx"
	"github.com/jvzantvoort/awxlog/internal/store"
	"github.com/jvzantvoort/awxlog/internal/summary"
	"github.com/jvzantvoort/awxlog/internal/version"
)

// Target names (data-model.md RunFolder, FR-010).
const (
	TargetDetails       = "job.json"
	TargetStdout        = "stdout.txt"
	TargetExtraVars     = "extra_vars.json"
	TargetHostSummaries = "host_summaries.json"
	TargetEvents        = "events.jsonl"
	TargetWorkflow      = "workflow.json"
	TargetNodes         = "workflow_nodes.json"
)

func writeJSON(path string, v any) error { return store.WriteJSONAtomic(path, v) }

// run downloads one non-workflow run into dir. When the folder is complete and
// !force it is reused without any request (FR-015b), unless isTop (the caller
// already decided).
func (f *Fetcher) run(ctx context.Context, dir, kind string, id, topID, parentWF int, isTop bool) result {
	if !isTop && store.Decide(dir, f.opt.Force) == store.Reused {
		s, err := summary.Read(dir)
		if err == nil {
			return result{status: s.Status, complete: true}
		}
	}
	existed := store.Exists(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return result{err: err}
	}
	if err := store.WritePending(dir, store.Token{Status: "unknown", Reason: store.ReasonInterrupted, ToolVersion: version.Version}); err != nil {
		return result{err: err}
	}

	j, raw, err := f.c.GetRun(ctx, kind, id)
	if err != nil {
		if awx.IsNotFound(err) {
			if !existed {
				_ = os.RemoveAll(dir)
			}
			return result{err: fmt.Errorf("%s %d no longer exists remotely (local files kept)", kind, id)}
		}
		return f.abort(ctx, dir, "unknown", []string{TargetDetails}, err)
	}
	var present, missing []string
	track := func(name string, err error) {
		if err != nil {
			if ctx.Err() == nil {
				f.log.Warn("target not saved", "server", f.c.Name, "id", id, "target", name, "error", err.Error())
			}
			missing = append(missing, name)
			return
		}
		present = append(present, name)
	}

	track(TargetDetails, writeJSON(filepath.Join(dir, TargetDetails), json.RawMessage(raw)))
	if awx.HasExtraVars(kind) {
		track(TargetExtraVars, writeJSON(filepath.Join(dir, TargetExtraVars), parseExtraVars(j.ExtraVars)))
	}
	track(TargetStdout, f.stdout(ctx, dir, kind, id))

	sum := summary.New(f.server(), &j, topID, parentWF, version.Version)
	if awx.HasHostSummaries(kind) {
		hs, _, err := f.c.HostSummaries(ctx, kind, id)
		if err == nil {
			rows := make([]map[string]any, 0, len(hs))
			for _, h := range hs {
				rows = append(rows, map[string]any{
					"host": h.Host(), "ok": h.OK, "changed": h.Changed, "failures": h.Failures, "dark": h.Dark,
					"skipped": h.Skipped, "ignored": h.Ignored, "rescued": h.Rescued, "processed": h.Processed,
				})
			}
			err = writeJSON(filepath.Join(dir, TargetHostSummaries), rows)
			sum.AddHostSummaries(hs)
		}
		track(TargetHostSummaries, err)
	}
	if awx.HasEvents(kind) {
		agg := &summary.Aggregator{}
		track(TargetEvents, f.events(ctx, dir, kind, id, agg))
		sum.FailedTasks = agg.FailedTasks()
	}
	if ctx.Err() != nil {
		return result{status: j.Status, err: errInterrupted}
	}
	sum.SetTargets(present, missing)
	if err := sum.Write(dir, writeJSON); err != nil {
		missing = append(missing, summary.FileName)
	}
	return f.finish(dir, j.Status, missing)
}

// finish applies the final token rule (FR-015a).
func (f *Fetcher) finish(dir, status string, missing []string) result {
	tok := store.FinalToken(status, awx.IsFinal(status), missing, version.Version)
	if tok == nil {
		if err := store.RemovePending(dir); err != nil {
			return result{status: status, err: err}
		}
		return result{status: status, complete: true}
	}
	if err := store.WritePending(dir, *tok); err != nil {
		return result{status: status, err: err}
	}
	return result{status: status, missing: missing}
}

// abort keeps an interrupted/incomplete token and reports err.
func (f *Fetcher) abort(ctx context.Context, dir, status string, missing []string, err error) result {
	if ctx.Err() != nil {
		return result{status: status, err: errInterrupted}
	}
	_ = store.WritePending(dir, store.Token{Status: status, Reason: store.ReasonIncomplete, Missing: missing, ToolVersion: version.Version})
	return result{status: status, err: err}
}

// stdout streams the complete log; a broken stream is retried from the start.
func (f *Fetcher) stdout(ctx context.Context, dir, kind string, id int) error {
	var err error
	for attempt := 0; attempt <= awx.MaxEventResumes; attempt++ {
		var rc io.ReadCloser
		rc, err = f.c.StreamStdout(ctx, kind, id)
		if err != nil {
			if awx.IsNotFound(err) {
				// some kinds/versions have no stdout endpoint: write an empty log
				return store.WriteFileAtomic(filepath.Join(dir, TargetStdout), nil)
			}
			return err
		}
		_, err = store.WriteStreamAtomic(filepath.Join(dir, TargetStdout), rc)
		_ = rc.Close()
		if err == nil || ctx.Err() != nil {
			return err
		}
		f.log.Warn("stdout stream interrupted, retrying", "server", f.c.Name, "id", id, "error", err.Error())
	}
	return err
}

// events streams events into events.jsonl, one JSON object per line.
func (f *Fetcher) events(ctx context.Context, dir, kind string, id int, agg *summary.Aggregator) error {
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		_, err := store.WriteStreamAtomic(filepath.Join(dir, TargetEvents), pr)
		_ = pr.CloseWithError(err)
		done <- err
	}()
	bw := bufio.NewWriterSize(pw, 64*1024)
	err := f.c.StreamEvents(ctx, kind, id, 0, func(raw json.RawMessage, ev awx.Event) error {
		agg.Observe(ev)
		var buf bytes.Buffer
		if cerr := json.Compact(&buf, raw); cerr != nil {
			return cerr
		}
		buf.WriteByte('\n')
		_, werr := bw.Write(buf.Bytes())
		return werr
	})
	if err == nil {
		err = bw.Flush()
	}
	_ = pw.CloseWithError(err) // a non-nil err aborts the atomic write (no partial file)
	werr := <-done
	if err != nil {
		return err
	}
	return werr
}

// parseExtraVars decodes extra_vars (JSON or YAML) without revealing anything
// the server masked (values stay e.g. "$encrypted$").
func parseExtraVars(s string) any {
	s = strings.TrimSpace(s)
	if s == "" {
		return map[string]any{}
	}
	var v any
	if err := json.Unmarshal([]byte(s), &v); err == nil {
		return v
	}
	if err := yaml.Unmarshal([]byte(s), &v); err == nil && v != nil {
		return normalizeYAML(v)
	}
	return map[string]any{"_raw": s}
}

func normalizeYAML(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			t[k] = normalizeYAML(x)
		}
		return t
	case map[any]any:
		m := make(map[string]any, len(t))
		for k, x := range t {
			m[fmt.Sprint(k)] = normalizeYAML(x)
		}
		return m
	case []any:
		for i, x := range t {
			t[i] = normalizeYAML(x)
		}
	}
	return v
}
