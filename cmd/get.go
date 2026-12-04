package cmd

import (
	"errors"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/jvzantvoort/awxlog/internal/awx"
	"github.com/jvzantvoort/awxlog/internal/fetch"
	"github.com/jvzantvoort/awxlog/internal/report"
	"github.com/jvzantvoort/awxlog/internal/resolve"
)

func (a *app) getCmd() *cobra.Command {
	get := &cobra.Command{
		Use:   "get",
		Short: "Download a single job or workflow by number",
		Long: `Download one run. Asking for a job that ran inside a workflow downloads the
whole top-level workflow and reports where the job was placed.`,
	}
	get.AddCommand(a.getKindCmd("job", awx.KindJob), a.getKindCmd("workflow", awx.KindWorkflowJob))
	return get
}

func (a *app) getKindCmd(use, kind string) *cobra.Command {
	var (
		servers  []string
		force    bool
		insecure bool
	)
	c := &cobra.Command{
		Use:   use + " ID",
		Short: "Download " + use + " ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := strconv.Atoi(args[0])
			if err != nil || id <= 0 {
				return usageErr("invalid %s id %q", use, args[0])
			}
			if _, err := outputFormat(cmd, "table", "json"); err != nil {
				return err
			}
			cfg, err := a.loadConfig(true)
			if err != nil {
				return err
			}
			if len(servers) == 0 && len(cfg.Servers) > 1 {
				return usageErr("more than one server configured: choose one with --server")
			}
			if len(servers) > 1 {
				return usageErr("get accepts exactly one --server")
			}
			if len(servers) == 0 {
				servers = cfg.Names()
			}
			clients, err := a.clients(cfg, servers, insecure)
			if err != nil {
				return err
			}
			c := clients[0]
			rep := report.New()
			rep.Server(c.Name)
			top, err := resolve.NewResolver(c).Get(cmd.Context(), kind, id)
			if err != nil {
				var nf *resolve.NotFoundError
				if errors.As(err, &nf) {
					return &exitError{code: report.ExitPartial, err: err}
				}
				rep.Unreachable(c.Name, err)
				return a.render(cmd, rep)
			}
			f := fetch.New(c, fetch.Options{Root: cfg.OutputDir, Force: force, Log: a.log})
			rep.Add(c.Name, f.TopLevel(cmd.Context(), top))
			return a.render(cmd, rep)
		},
	}
	c.Flags().StringSliceVarP(&servers, "server", "s", nil, "server to query (required when several are configured)")
	c.Flags().BoolVar(&force, "force", false, "download again even when the local copy is complete")
	c.Flags().BoolVar(&insecure, "insecure", false, "skip TLS verification for the --server named")
	return c
}
