package cli

import (
	"fmt"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/resolve"
	"github.com/BBDXF/oh-my-mise/internal/source"
	"github.com/spf13/cobra"
)

func updateCmd() *cobra.Command {
	return &cobra.Command{
		Use: "update", Short: "Refresh source indexes (currently: brew)",
		RunE: func(c *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			b := source.NewBrew(cfg.Brew.API)
			fmt.Fprintln(c.OutOrStdout(), "downloading", b.API)
			return b.Update(c.Context())
		},
	}
}

func searchCmd() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use: "search <query>", Short: "Search indexes (currently: brew)", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			ps, err := source.NewBrew(cfg.Brew.API).Search(c.Context(), a[0], limit)
			if err != nil {
				return err
			}
			for _, p := range ps {
				fmt.Fprintf(c.OutOrStdout(), "brew  %-24s %-10s %s\n", p.Name, p.Version, p.Desc)
			}
			return nil
		},
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 20, "max results")
	return cmd
}

func printCandidates(c *cobra.Command, cands []resolve.Candidate) {
	w := c.OutOrStdout()
	for i, cd := range cands {
		spec := cd.Spec
		if spec == "" {
			spec = "(none)"
		}
		fmt.Fprintf(w, " %d. %-34s confidence=%-3d supported=%v\n", i+1, spec, cd.Confidence, cd.Supported)
		for _, n := range cd.Notes {
			fmt.Fprintf(w, "      - %s\n", n)
		}
	}
}

func infoCmd() *cobra.Command {
	return &cobra.Command{
		Use: "info <name>", Short: "Show a brew formula and its mise install candidates", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			p, ok := source.NewBrew(cfg.Brew.API).Get(a[0])
			if !ok {
				return fmt.Errorf("%s: not found in brew index (run `omm update`?)", a[0])
			}
			r := &resolve.BrewResolver{Registry: mise.Registry(c.Context(), cfg)}
			cands, err := r.Resolve(c.Context(), p)
			if err != nil {
				return err
			}
			fmt.Fprintf(c.OutOrStdout(), "%s %s\n%s\nhomepage: %s\nupstream: %s\n\ncandidates:\n", p.Name, p.Version, p.Desc, p.Homepage, p.Upstream)
			printCandidates(c, cands)
			return nil
		},
	}
}
