package report

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"text/tabwriter"
)

// RenderJSON writes the report as JSON.
func (r *RequestReport) RenderJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// RenderTable writes one row per top-level run followed by per-server totals
// (contracts/cli.md `update`).
func (r *RequestReport) RenderTable(w io.Writer) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "SERVER\tID\tKIND\tOUTCOME\tSTATUS\tPATH")
	for _, s := range r.Servers {
		runs := append([]RunEntry(nil), s.Runs...)
		sort.Slice(runs, func(i, j int) bool { return runs[i].ID < runs[j].ID })
		for _, e := range runs {
			fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%s\t%s\n", s.Name, e.ID, e.Kind, e.Outcome, dash(e.Status), dash(e.Path))
		}
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	fmt.Fprintln(w)
	if r.DryRun {
		fmt.Fprintln(w, "dry run: nothing was written")
	}
	for _, s := range r.Servers {
		c := s.Counts
		line := fmt.Sprintf("%s: %d downloaded, %d refreshed, %d reused, %d pending, %d failed", s.Name, c.Downloaded, c.Refreshed, c.Reused, c.Pending, c.Failed)
		if c.Locked > 0 {
			line += fmt.Sprintf(", %d locked", c.Locked)
		}
		if !s.Reachable {
			line += " (unreachable: " + s.Error + ")"
		}
		fmt.Fprintln(w, line)
		for _, e := range s.Runs {
			if e.Error != "" {
				fmt.Fprintf(w, "  %d: %s\n", e.ID, e.Error)
			}
			if e.Note != "" {
				fmt.Fprintf(w, "  %d: %s\n", e.ID, e.Note)
			}
		}
	}
	return nil
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
