package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/jvzantvoort/awxlog/internal/config"
	"github.com/jvzantvoort/awxlog/internal/listing"
	"github.com/jvzantvoort/awxlog/internal/report"
	"github.com/jvzantvoort/awxlog/internal/summary"
	"github.com/jvzantvoort/awxlog/internal/timeparse"
)

func (a *app) listCmd() *cobra.Command {
	var (
		f            listing.Filter
		since, until string
		validate     bool
	)
	c := &cobra.Command{
		Use:   "list",
		Short: "List downloaded workflows and jobs (local only, no server contact)",
		Example: `  awxlog list --kind workflow --failed
  awxlog list --pending -o name`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			o, err := outputFormat(cmd, "table", "json", "name")
			if err != nil {
				return err
			}
			if f.Kind != "" && f.Kind != "workflow" && f.Kind != "job" {
				return usageErr("--kind must be workflow or job")
			}
			if f.Sort != "started" && f.Sort != "id" && f.Sort != "server" {
				return usageErr("--sort must be started, id or server")
			}
			for _, x := range []struct {
				v   string
				dst **time.Time
			}{{since, &f.Since}, {until, &f.Until}} {
				if x.v == "" {
					continue
				}
				t, err := parsePoint(x.v)
				if err != nil {
					return usageErr("%v", err)
				}
				*x.dst = &t
			}
			// list never needs the config, but honours output_dir from it.
			root := config.DefaultOutputDir
			if cfg, err := config.Load(a.v, false); err == nil {
				root = cfg.OutputDir
			} else if d := a.v.GetString("output_dir"); d != "" {
				root = config.ExpandHome(d)
			}
			all, err := listing.Walk(root)
			if err != nil {
				if os.IsNotExist(err) {
					all = nil
				} else {
					return &exitError{code: report.ExitPartial, err: err}
				}
			}
			entries := listing.Apply(all, f)
			if validate {
				bad := 0
				for _, e := range entries {
					for _, p := range e.SummaryFiles {
						b, err := os.ReadFile(p)
						if err == nil {
							err = summary.Validate(b)
						}
						if err != nil {
							bad++
							fmt.Fprintf(a.stderr, "%s: %v\n", p, err)
						}
					}
				}
				if bad > 0 {
					defer func() { fmt.Fprintf(a.stderr, "%d invalid summary files\n", bad) }()
				}
			}
			switch o {
			case "json":
				if entries == nil {
					entries = []listing.Entry{}
				}
				enc := json.NewEncoder(a.stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(entries)
			case "name":
				for _, e := range entries {
					fmt.Fprintln(a.stdout, e.Path)
				}
				return nil
			}
			tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "SERVER\tORG\tPROJECT\tID\tKIND\tSTATUS\tSTARTED\tJOBS\tFAILED\tPENDING")
			for _, e := range entries {
				started := "-"
				if e.Started != nil {
					started = e.Started.UTC().Format(time.RFC3339)
				}
				kind := "job"
				if e.Kind == "workflow_job" {
					kind = "workflow"
				} else if e.Kind != "job" && e.Kind != "" {
					kind = e.Kind
				}
				pending := "no"
				if e.Pending {
					pending = "yes"
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\t%s\t%s\t%d\t%d\t%s\n", e.Server, e.Org, e.Project, e.ID, kind, e.Status, started, e.Jobs, e.Failed, pending)
			}
			return tw.Flush()
		},
	}
	fl := c.Flags()
	fl.StringSliceVarP(&f.Servers, "server", "s", nil, "server folder filter")
	fl.StringSliceVar(&f.Orgs, "org", nil, "organisation folder filter")
	fl.StringSliceVar(&f.Projects, "project", nil, "project folder filter")
	fl.StringVar(&f.Kind, "kind", "", "workflow or job (default: both)")
	fl.StringSliceVar(&f.Statuses, "status", nil, "status filter")
	fl.StringVar(&since, "since", "", "only runs started at or after this time")
	fl.StringVar(&until, "until", "", "only runs started before this time")
	fl.BoolVar(&f.PendingOnly, "pending", false, "only runs with an awxlog.pending token")
	fl.BoolVar(&f.FailedOnly, "failed", false, "only runs with a failed or errored job")
	fl.StringVar(&f.Sort, "sort", "started", "sort by started (newest first), id or server")
	fl.BoolVar(&validate, "validate-summaries", false, "validate summary.json files against the schema")
	_ = fl.MarkHidden("validate-summaries")
	return c
}

// parsePoint parses an absolute time or a duration counted back from now.
func parsePoint(s string) (time.Time, error) {
	if d, ok := timeparse.Duration(s); ok {
		return time.Now().UTC().Add(-d), nil
	}
	return timeparse.Absolute(s, time.Local)
}
