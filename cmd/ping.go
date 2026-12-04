package cmd

import (
	"encoding/json"
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/jvzantvoort/awxlog/internal/awx"
	"github.com/jvzantvoort/awxlog/internal/report"
)

type pingResult struct {
	Server  string `json:"server"`
	URL     string `json:"url"`
	APIPath string `json:"api_path"`
	Type    string `json:"type"`
	Version string `json:"version"`
	TLS     string `json:"tls"`
	Auth    string `json:"auth"`
	Result  string `json:"result"`
	Error   string `json:"error,omitempty"`
}

func (a *app) pingCmd() *cobra.Command {
	var (
		servers  []string
		insecure bool
	)
	c := &cobra.Command{
		Use:   "ping",
		Short: "Check reachability, TLS trust and credentials of the configured servers",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			o, err := outputFormat(cmd, "table", "json")
			if err != nil {
				return err
			}
			cfg, err := a.loadConfig(true)
			if err != nil {
				return err
			}
			clients, err := a.clients(cfg, servers, insecure)
			if err != nil {
				return err
			}
			var results []pingResult
			failed := false
			for _, c := range clients {
				r := pingResult{Server: c.Name, URL: c.URL(), TLS: c.TLSMode, Auth: "-", Result: "ok"}
				if err := c.Detect(cmd.Context()); err != nil {
					r.Result, r.Error = "error", err.Error()
					failed = true
				} else {
					r.APIPath, r.Type, r.Version = c.APIPath(), c.ServerType, c.ServerVersion
					if _, err := c.GetJSON(cmd.Context(), "config/", nil, nil); err != nil {
						r.Result, r.Error, failed = "error", err.Error(), true
						if awx.IsAuth(err) {
							r.Auth = "failed"
						}
					} else {
						r.Auth = "ok"
					}
				}
				results = append(results, r)
			}
			if o == "json" {
				enc := json.NewEncoder(a.stdout)
				enc.SetIndent("", "  ")
				if err := enc.Encode(results); err != nil {
					return err
				}
			} else {
				tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
				fmt.Fprintln(tw, "SERVER\tURL\tAPI_PATH\tTYPE\tVERSION\tTLS\tAUTH\tRESULT")
				for _, r := range results {
					fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.Server, r.URL, dash(r.APIPath), dash(r.Type), dash(r.Version), r.TLS, r.Auth, r.Result)
				}
				_ = tw.Flush()
				for _, r := range results {
					if r.Error != "" {
						fmt.Fprintf(a.stderr, "%s: %s\n", r.Server, r.Error)
					}
				}
			}
			if failed {
				return &exitError{code: report.ExitPartial}
			}
			return nil
		},
	}
	c.Flags().StringSliceVarP(&servers, "server", "s", nil, "servers to check (default: all enabled)")
	c.Flags().BoolVar(&insecure, "insecure", false, "skip TLS verification for the servers named with --server")
	return c
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
