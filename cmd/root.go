// Package cmd wires the awxlog commands (contracts/cli.md).
package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/jvzantvoort/awxlog/internal/awx"
	"github.com/jvzantvoort/awxlog/internal/config"
	"github.com/jvzantvoort/awxlog/internal/report"
	"github.com/jvzantvoort/awxlog/internal/version"
)

// exitError carries an exit code (R14). A nil err means "already reported".
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string {
	if e.err == nil {
		return fmt.Sprintf("exit %d", e.code)
	}
	return e.err.Error()
}

func usageErr(format string, a ...any) error {
	return &exitError{code: report.ExitUsage, err: fmt.Errorf(format, a...)}
}

// app is the per-invocation state.
type app struct {
	v      *viper.Viper
	log    *slog.Logger
	stdout io.Writer
	stderr io.Writer
	// sleep overrides retry sleeping (tests).
	sleep awx.Sleeper
}

// Execute runs awxlog with os.Args and returns the exit code.
func Execute() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
}

// Run executes awxlog with args, writing to the given streams.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return runWith(ctx, args, stdout, stderr, nil)
}

func runWith(ctx context.Context, args []string, stdout, stderr io.Writer, sleep awx.Sleeper) int {
	a := &app{v: viper.NewWithOptions(viper.KeyDelimiter("::")), stdout: stdout, stderr: stderr, sleep: sleep}
	root := a.rootCmd()
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return report.ExitOK
	}
	var ee *exitError
	if errors.As(err, &ee) {
		if ee.err != nil {
			fmt.Fprintln(stderr, "Error:", ee.err)
		}
		return ee.code
	}
	fmt.Fprintln(stderr, "Error:", err)
	if strings.HasPrefix(err.Error(), "unknown command") || strings.Contains(err.Error(), "flag") ||
		strings.Contains(err.Error(), "arg(s)") {
		return report.ExitUsage
	}
	return report.ExitPartial
}

func (a *app) rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "awxlog",
		Short: "Download job and workflow logs from AWX, AAP and Ascender",
		Long: `awxlog downloads job and workflow runs from one or more AWX, Red Hat Ansible
Automation Platform and Ascender servers into a stable tree:

  <server>/<organisation>/<project>/<workflow|job id>/<job id>/

Workflows use "_workflows" as their project folder. A folder containing
awxlog.pending is incomplete or still running and is refreshed on the next
request; a folder without it is final and reused as-is.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       version.Version,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return a.setupLogging()
		},
	}
	root.SetVersionTemplate(version.String() + "\n")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &exitError{code: report.ExitUsage, err: err}
	})
	pf := root.PersistentFlags()
	pf.String("config", "", "config file (default $XDG_CONFIG_HOME/awxlog/config.yaml)")
	pf.StringP("output-dir", "d", "", "root of the download tree (default: output_dir from config, else .)")
	pf.String("log-level", "info", "log level: debug|info|warn|error")
	pf.String("log-format", "text", "log format on stderr: text|json")
	pf.StringP("output", "o", "table", "result format on stdout: table|json (list: also name)")

	config.SetDefaults(a.v)
	_ = a.v.BindPFlag("config", pf.Lookup("config"))
	_ = a.v.BindPFlag("output_dir", pf.Lookup("output-dir"))
	_ = a.v.BindPFlag("log_level", pf.Lookup("log-level"))
	_ = a.v.BindPFlag("log_format", pf.Lookup("log-format"))

	root.AddCommand(a.versionCmd(), a.getCmd(), a.updateCmd(), a.listCmd(), a.pingCmd())
	return root
}

// secretKeys are redacted from every log record (FR-007).
var secretKeys = map[string]bool{"authorization": true, "token": true, "password": true, "secret": true}

func (a *app) setupLogging() error {
	var level slog.Level
	if err := level.UnmarshalText([]byte(a.v.GetString("log_level"))); err != nil {
		return usageErr("--log-level: %v", err)
	}
	opts := &slog.HandlerOptions{Level: level, ReplaceAttr: func(_ []string, at slog.Attr) slog.Attr {
		if secretKeys[strings.ToLower(at.Key)] {
			return slog.String(at.Key, "[REDACTED]")
		}
		return at
	}}
	switch a.v.GetString("log_format") {
	case "text", "":
		a.log = slog.New(slog.NewTextHandler(a.stderr, opts))
	case "json":
		a.log = slog.New(slog.NewJSONHandler(a.stderr, opts))
	default:
		return usageErr("--log-format must be text or json")
	}
	return nil
}

// outputFormat validates -o against the allowed values.
func outputFormat(cmd *cobra.Command, allowed ...string) (string, error) {
	o, _ := cmd.Flags().GetString("output")
	for _, a := range allowed {
		if o == a {
			return o, nil
		}
	}
	return "", usageErr("-o/--output must be one of %s", strings.Join(allowed, ", "))
}

// loadConfig reads and validates the config; problems are usage errors (exit 2).
func (a *app) loadConfig(required bool) (*config.Config, error) {
	cfg, err := config.Load(a.v, required)
	if err != nil {
		return nil, &exitError{code: report.ExitUsage, err: err}
	}
	if required {
		if err := cfg.Validate(); err != nil {
			return nil, &exitError{code: report.ExitUsage, err: err}
		}
	}
	for _, w := range cfg.Warnings {
		a.log.Warn(w)
	}
	if cfg.OutputDir == "" {
		cfg.OutputDir = config.DefaultOutputDir
	}
	return cfg, nil
}

// clients builds one client per selected server. --insecure applies only to
// the servers named with --server (R4).
func (a *app) clients(cfg *config.Config, names []string, insecure bool) ([]*awx.Client, error) {
	if insecure && len(names) == 0 {
		return nil, usageErr("--insecure requires at least one --server")
	}
	servers, err := cfg.Select(names)
	if err != nil {
		return nil, &exitError{code: report.ExitUsage, err: err}
	}
	if len(servers) == 0 {
		return nil, usageErr("no enabled servers configured")
	}
	out := make([]*awx.Client, 0, len(servers))
	for _, s := range servers {
		c, err := awx.New(s, awx.Options{Insecure: insecure, Logger: a.log, Sleep: a.sleep})
		if err != nil {
			return nil, &exitError{code: report.ExitUsage, err: err}
		}
		out = append(out, c)
	}
	return out, nil
}

func (a *app) render(cmd *cobra.Command, rep *report.RequestReport) error {
	code := rep.Finish()
	o, _ := cmd.Flags().GetString("output")
	var err error
	if o == "json" {
		err = rep.RenderJSON(a.stdout)
	} else {
		err = rep.RenderTable(a.stdout)
	}
	if err != nil {
		return err
	}
	if code != report.ExitOK {
		return &exitError{code: code}
	}
	return nil
}

// NewRootCommand returns the command tree (used for documentation generation).
func NewRootCommand() *cobra.Command {
	a := &app{v: viper.NewWithOptions(viper.KeyDelimiter("::")), stdout: os.Stdout, stderr: os.Stderr}
	return a.rootCmd()
}
