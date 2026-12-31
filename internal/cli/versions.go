package cli

import (
	"encoding/json"
	"fmt"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/service"
	"github.com/spf13/cobra"
)

func versionsCmd() *cobra.Command {
	var asJSON bool
	var last int
	cmd := &cobra.Command{
		Use: "versions <tool>", Short: "List installable versions (use one with `omm install tool@version`)", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			vs, err := service.Versions(c.Context(), cfg, a[0])
			if err != nil {
				return err
			}
			if last > 0 && len(vs) > last {
				vs = vs[len(vs)-last:]
			}
			if asJSON {
				return json.NewEncoder(c.OutOrStdout()).Encode(vs)
			}
			for _, v := range vs {
				fmt.Fprintln(c.OutOrStdout(), v)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON array")
	cmd.Flags().IntVar(&last, "last", 0, "only the newest N versions")
	return cmd
}
