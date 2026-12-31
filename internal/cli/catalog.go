package cli

import (
	"fmt"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/resolve"
	"github.com/BBDXF/oh-my-mise/internal/source"
	"github.com/BBDXF/oh-my-mise/internal/system"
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
			if !cfg.Brew.Enabled {
				fmt.Fprintln(c.OutOrStdout(), "brew index disabled (brew.enabled=false); nothing to update")
				return nil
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
		Use: "search <query>", Short: "Search mise (registry, aqua, installed plugins such as scoop) and the brew index", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			w := c.OutOrStdout()
			if m, err := mise.Command(c.Context(), cfg, "search", a[0]); err == nil {
				if out, err := m.Output(); err == nil {
					n := 0
					for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
						if f := strings.Fields(line); len(f) > 0 && n < limit {
							fmt.Fprintf(w, "mise  %s\n", f[0])
							n++
						}
					}
				}
			}
			if cfg.System.Enabled {
				for _, m := range system.Detect(cfg.System.Managers) {
					pk, err := m.Search(c.Context(), a[0], limit)
					if err != nil {
						continue
					}
					for _, p := range pk {
						fmt.Fprintf(w, "%-6s %-24s %-12s %s\n", m.Name, p.Name, p.Version, p.Desc)
					}
				}
			}
			if !cfg.Brew.Enabled {
				return nil
			}
			ps, err := freshBrew(c, cfg).Search(c.Context(), a[0], limit)
			if err != nil {
				fmt.Fprintln(c.ErrOrStderr(), "note:", err)
				return nil
			}
			for _, p := range ps {
				fmt.Fprintf(w, "brew  %-24s %-10s %s\n", p.Name, p.Version, p.Desc)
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
			spec = "(" + cd.Backend + ")"
		}
		fmt.Fprintf(w, " %d. %-34s confidence=%-3d supported=%v\n", i+1, spec, cd.Confidence, cd.Supported)
		for _, n := range cd.Notes {
			fmt.Fprintf(w, "      - %s\n", n)
		}
		if cd.Command != "" {
			fmt.Fprintf(w, "      $ %s   (not run by omm)\n", cd.Command)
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
			if !cfg.Brew.Enabled {
				return fmt.Errorf("brew index disabled (set brew.enabled=true); use `omm install %s` to see mise/Scoop candidates", a[0])
			}
			p, ok := freshBrew(c, cfg).Get(a[0])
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

// freshBrew returns the brew source, refreshing the cached index first if it is missing or stale.
func freshBrew(c *cobra.Command, cfg config.Config) *source.Brew {
	b := source.NewBrew(cfg.Brew.API)
	_ = b.EnsureFresh(c.Context(), cfg.Brew.TTLDuration(), func(f string, a ...any) { fmt.Fprintf(c.ErrOrStderr(), f+"\n", a...) })
	return b
}
