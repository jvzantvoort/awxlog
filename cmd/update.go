package cmd

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/jvzantvoort/awxlog/internal/awx"
	"github.com/jvzantvoort/awxlog/internal/fetch"
	"github.com/jvzantvoort/awxlog/internal/report"
	"github.com/jvzantvoort/awxlog/internal/resolve"
	"github.com/jvzantvoort/awxlog/internal/store"
	"github.com/jvzantvoort/awxlog/internal/timeparse"
)

func (a *app) updateCmd() *cobra.Command {
	var (
		servers, orgs, projects, templates, statuses, types []string
		since, until, by                                    string
		force, insecure, dryRun                             bool
		concurrency                                         int
	)
	c := &cobra.Command{
		Use:   "update",
		Short: "Download every run in a time window (default: the last 7 days)",
		Long: `Download every job and workflow that started (or finished, with --by finished)
in [--since, --until) from all enabled servers or those named with --server.

Times: RFC 3339, YYYY-MM-DD, "YYYY-MM-DD HH:MM" (local time) or a duration
such as 7d, 36h, 2w, 90m counted back from --until.

Runs whose local folder is complete are reused; runs with awxlog.pending are
refreshed. A job that ran inside a workflow is stored with its workflow.`,
		Example: `  awxlog update
  awxlog update --since 2026-12-01 -s awx-prod
  awxlog update --since 1d --org Ops --status failed -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if _, err := outputFormat(cmd, "table", "json"); err != nil {
				return err
			}
			if by != "started" && by != "finished" {
				return usageErr("--by must be started or finished")
			}
			for _, t := range types {
				if !awx.ValidKind(t) {
					return usageErr("--type %q: must be one of %v", t, awx.Kinds())
				}
			}
			win, err := timeparse.ParseWindow(since, until, time.Now())
			if err != nil {
				return usageErr("%v", err)
			}
			cfg, err := a.loadConfig(true)
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("concurrency") {
				cfg.Concurrency = concurrency
			}
			if cfg.Concurrency < 1 {
				return usageErr("--concurrency must be >= 1")
			}
			clients, err := a.clients(cfg, servers, insecure)
			if err != nil {
				return err
			}
			rep := report.New()
			rep.Window = &report.Window{Since: win.Since, Until: win.Until, By: by}
			rep.DryRun = dryRun
			q := resolve.Query{
				Since: win.Since, Until: win.Until, By: by, Types: types,
				Filters: resolve.Filters{Orgs: orgs, Projects: projects, Templates: templates, Statuses: statuses},
			}
			jobs := a.plan(cmd.Context(), clients, q, rep, fetch.Options{Root: cfg.OutputDir, Force: force, DryRun: dryRun, Log: a.log})
			fetch.Run(cmd.Context(), jobs, cfg.Concurrency, rep)
			if cmd.Context().Err() != nil {
				a.log.Warn("interrupted: folders left with awxlog.pending will be refreshed next time")
			}
			return a.render(cmd, rep)
		},
	}
	f := c.Flags()
	f.StringSliceVarP(&servers, "server", "s", nil, "servers to query (default: all enabled)")
	f.StringVar(&since, "since", timeparse.DefaultSince, "start of the window")
	f.StringVar(&until, "until", "", "end of the window, exclusive (default: now)")
	f.StringVar(&by, "by", "started", "timestamp that decides the window: started|finished")
	f.StringSliceVar(&orgs, "org", nil, "organisation filter")
	f.StringSliceVar(&projects, "project", nil, "project filter (a workflow is kept when any child matches)")
	f.StringSliceVar(&templates, "template", nil, "template name filter")
	f.StringSliceVar(&statuses, "status", nil, "remote status filter")
	f.StringSliceVar(&types, "type", []string{awx.KindJob, awx.KindWorkflowJob}, "run types to include")
	f.BoolVar(&force, "force", false, "download again even when the local copy is complete")
	f.IntVarP(&concurrency, "concurrency", "j", 4, "top-level runs fetched in parallel")
	f.BoolVar(&insecure, "insecure", false, "skip TLS verification for the servers named with --server")
	f.BoolVar(&dryRun, "dry-run", false, "show what would be downloaded, reused or refreshed; write nothing")
	return c
}

// plan resolves the window on every server in parallel. Unreachable servers
// are recorded and skipped (FR-019).
func (a *app) plan(ctx context.Context, clients []*awx.Client, q resolve.Query, rep *report.RequestReport, opt fetch.Options) []fetch.Job {
	var (
		mu   sync.Mutex
		jobs []fetch.Job
		wg   sync.WaitGroup
	)
	for _, c := range clients {
		rep.Server(c.Name)
	}
	for _, c := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := resolve.ListInWindow(ctx, c, q)
			if err != nil {
				a.log.Error("server unavailable", "server", c.Name, "error", err.Error())
				rep.Unreachable(c.Name, err)
				return
			}
			r := resolve.NewResolver(c)
			tops, errs := resolve.Dedupe(ctx, r, items, q.Filters)
			for _, e := range errs {
				rep.Add(c.Name, report.RunEntry{ID: e.ID, Kind: e.Kind, Outcome: store.Failed, Error: e.Err.Error()})
			}
			a.log.Info("window resolved", "server", c.Name, "since", q.Since.Format(time.RFC3339), "until", q.Until.Format(time.RFC3339),
				"by", q.By, "types", strings.Join(q.Types, ","), "matched", len(items), "top_level_runs", len(tops))
			f := fetch.New(c, opt)
			mu.Lock()
			for _, t := range tops {
				jobs = append(jobs, fetch.Job{Fetcher: f, Top: t})
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	return jobs
}
