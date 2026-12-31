package cli

import (
	"fmt"
	"text/tabwriter"

	"github.com/BBDXF/oh-my-mise/internal/cache"
	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/resolve"
	"github.com/BBDXF/oh-my-mise/internal/search"
	"github.com/spf13/cobra"
)

func logTo(c *cobra.Command) refresh.Logf {
	return func(f string, a ...any) { fmt.Fprintf(c.ErrOrStderr(), f+"\n", a...) }
}

func updateCmd() *cobra.Command {
	return &cobra.Command{
		Use: "update [mirrors|hosts|brew|scoop]...", Short: "Force-refresh caches (all enabled ones if none named)",
		ValidArgs: cache.Names(),
		RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			return refresh.Run(c.Context(), cfg, a, true, logTo(c))
		},
	}
}

func cacheCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "cache", Short: "Inspect and manage all caches (one TTL: [cache] ttl)"}
	cmd.AddCommand(
		&cobra.Command{Use: "status", Short: "Show every cache item, its age and size", RunE: func(c *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			ttl := cfg.CacheTTL()
			enabled := map[string]bool{}
			for _, n := range refresh.Enabled(cfg) {
				enabled[n] = true
			}
			tw := tabwriter.NewWriter(c.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintf(tw, "ITEM\tENABLED\tSTATE\tUPDATED\tSIZE\tPATH\n")
			for _, e := range cache.Status() {
				state, upd := "missing", "-"
				if e.Present {
					state = "fresh"
					if cache.Stale(e.Name, ttl) {
						state = "stale"
					}
					if !e.Updated.IsZero() {
						upd = e.Updated.Format("2006-01-02 15:04")
					}
				}
				fmt.Fprintf(tw, "%s\t%v\t%s\t%s\t%s\t%s\n", e.Name, enabled[e.Name], state, upd, humanSize(e.Size), e.Path)
			}
			tw.Flush()
			fmt.Fprintf(c.OutOrStdout(), "ttl: %s (cache.ttl)\n", cfg.Cache.TTL)
			return nil
		}},
		&cobra.Command{Use: "refresh [item...]", Short: "Refresh stale caches (or force the named ones)", RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			return refresh.Run(c.Context(), cfg, a, len(a) > 0, logTo(c))
		}},
		&cobra.Command{Use: "clean [item...]", Short: "Delete caches (all if none named)", RunE: func(c *cobra.Command, a []string) error {
			return cache.Clean(a...)
		}},
	)
	return cmd
}

func humanSize(n int64) string {
	switch {
	case n <= 0:
		return "-"
	case n < 1<<20:
		return fmt.Sprintf("%dK", n>>10)
	default:
		return fmt.Sprintf("%.1fM", float64(n)/(1<<20))
	}
}

func searchCmd() *cobra.Command {
	var limit int
	var latest bool
	cmd := &cobra.Command{
		Use: "search <query>", Short: "Search Scoop, mise (registry/aqua), brew and the OS package manager, with versions", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			rows := search.Run(c.Context(), cfg, a[0], search.Options{Limit: limit, Latest: latest}, logTo(c))
			tw := tabwriter.NewWriter(c.OutOrStdout(), 0, 4, 2, ' ', 0)
			for _, r := range rows {
				v := r.Version
				if v == "" {
					v = "-"
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.Source, r.Name, v, r.Desc)
			}
			return tw.Flush()
		},
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 20, "max results per source")
	cmd.Flags().BoolVar(&latest, "latest", false, "resolve missing versions of mise registry hits with `mise latest` (network, slower)")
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
			p, ok := refresh.EnsureBrew(c.Context(), cfg, logTo(c)).Get(a[0])
			if !ok {
				return fmt.Errorf("%s: not found in brew index", a[0])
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
