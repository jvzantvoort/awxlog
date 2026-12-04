package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/jvzantvoort/awxlog/internal/version"
)

func (a *app) versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			o, err := outputFormat(cmd, "table", "json")
			if err != nil {
				return err
			}
			if o == "json" {
				enc := json.NewEncoder(a.stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(version.Info())
			}
			_, err = fmt.Fprintln(a.stdout, version.String())
			return err
		},
	}
}
