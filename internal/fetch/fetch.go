// Package fetch downloads top-level runs into the layout, applying the
// token/reuse rules (R9, R10) and building summaries.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/jvzantvoort/awxlog/internal/awx"
	"github.com/jvzantvoort/awxlog/internal/layout"
	"github.com/jvzantvoort/awxlog/internal/report"
	"github.com/jvzantvoort/awxlog/internal/resolve"
	"github.com/jvzantvoort/awxlog/internal/store"
	"github.com/jvzantvoort/awxlog/internal/summary"
)

// Options for a fetch.
type Options struct {
	Root   string
	Force  bool
	DryRun bool
	Log    *slog.Logger
}

// Fetcher downloads runs from one server.
type Fetcher struct {
	c   *awx.Client
	opt Options
	log *slog.Logger
}

// New creates a fetcher for client c.
func New(c *awx.Client, opt Options) *Fetcher {
	l := opt.Log
	if l == nil {
		l = slog.New(slog.DiscardHandler)
	}
	return &Fetcher{c: c, opt: opt, log: l}
}

func (f *Fetcher) server() summary.Server {
	return summary.Server{Name: f.c.Name, Type: f.c.ServerType, Version: f.c.ServerVersion}
}

// TopDir resolves the folder of a top-level run, reusing an existing one (R8).
func (f *Fetcher) TopDir(t resolve.TopLevelRun) string {
	if d, ok := layout.FindExisting(f.opt.Root, f.c.Name, t.Run.ID); ok {
		return d
	}
	org := ""
	if o := t.Run.SummaryFields.Organization; o != nil {
		org = o.Name
	}
	proj := ""
	if p := t.Run.SummaryFields.Project; p != nil {
		proj = p.Name
	}
	return layout.TopDir(f.opt.Root, f.c.Name, layout.OrgDir(org), layout.ProjectDir(t.IsWorkflow(), proj), t.Run.ID)
}

// decisionDir is where the reuse decision for a top-level run is taken.
func decisionDir(top string, t resolve.TopLevelRun) string {
	if t.IsWorkflow() {
		return top
	}
	return layout.RunDir(top, t.Run.ID)
}

func (f *Fetcher) rel(p string) string {
	if r, err := filepath.Rel(f.opt.Root, p); err == nil {
		return filepath.ToSlash(r)
	}
	return p
}

// TopLevel downloads (or reuses) one top-level run and returns its report entry.
func (f *Fetcher) TopLevel(ctx context.Context, t resolve.TopLevelRun) report.RunEntry {
	top := f.TopDir(t)
	e := report.RunEntry{ID: t.Run.ID, Kind: t.Run.Type, Path: f.rel(top), Status: t.Run.Status}
	if t.Requested != nil {
		e.Note = fmt.Sprintf("%s %d is part of workflow %d; stored in %s", t.Requested.Type, t.Requested.ID, t.Run.ID,
			f.rel(layout.RunDir(top, t.Requested.ID)))
	}
	decision := store.Decide(decisionDir(top, t), f.opt.Force)

	if f.opt.DryRun {
		e.Outcome = decision
		return e
	}
	unlock, ok, err := store.TryLock(top)
	if err != nil {
		e.Outcome, e.Error = store.Failed, err.Error()
		return e
	}
	if !ok {
		f.log.Warn("run locked by another awxlog process", "server", f.c.Name, "id", t.Run.ID)
		e.Outcome, e.Error = store.Locked, "locked by another awxlog process"
		return e
	}
	defer unlock()
	// Re-check under the lock: another process may have just finished it.
	decision = store.Decide(decisionDir(top, t), f.opt.Force)
	if decision == store.Reused {
		e.Outcome = store.Reused
		if s, err := summary.Read(decisionDir(top, t)); err == nil {
			e.Status = s.Status
		}
		return e
	}

	var res result
	if t.IsWorkflow() {
		res = f.workflow(ctx, top, top, t.Run.ID, t.Run.ID, 0, true)
	} else {
		res = f.run(ctx, layout.RunDir(top, t.Run.ID), t.Run.Type, t.Run.ID, t.Run.ID, 0, true)
	}
	e.Status = res.status
	if res.err != nil && decision == store.Downloaded {
		cleanupEmpty(top)
	}
	switch {
	case res.err != nil:
		e.Outcome, e.Error = store.Failed, res.err.Error()
	case !res.complete && len(res.missing) > 0:
		e.Outcome, e.Error = store.Failed, fmt.Sprintf("incomplete, missing: %v (will be retried on next request)", res.missing)
	case !res.complete:
		e.Outcome = store.Pending
	default:
		e.Outcome = decision
	}
	return e
}

// result of fetching one folder.
type result struct {
	status   string
	complete bool
	missing  []string
	err      error
}

// cleanupEmpty removes a folder tree that contains nothing but the lock, used
// when a brand-new download fails before any data was written.
func cleanupEmpty(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Name() != store.LockFile {
			return
		}
	}
	_ = os.RemoveAll(dir)
}

// errInterrupted marks cancellation (the token stays "interrupted").
var errInterrupted = errors.New("interrupted")
