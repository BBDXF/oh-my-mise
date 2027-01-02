package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/cache"
	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/daemon"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/resolve"
	"github.com/BBDXF/oh-my-mise/internal/search"
	"github.com/BBDXF/oh-my-mise/internal/service"
	"github.com/BBDXF/oh-my-mise/internal/source"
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
			if dc := daemon.Connect(); dc != nil {
				return dc.Submit(c.Context(), "/api/update", map[string]any{"items": a}, c.OutOrStdout())
			}
			return refresh.Run(c.Context(), cfg, a, true, logTo(c))
		},
	}
}

func cacheCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "cache", Short: "Inspect and manage all caches (one TTL: [cache] ttl)"}
	cmd.AddCommand(
		withFlags(&cobra.Command{Use: "status", Short: "Show every cache item, its age and size", RunE: func(c *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			ttl := cfg.CacheTTL()
			enabled := map[string]bool{}
			for _, n := range refresh.Enabled(cfg) {
				enabled[n] = true
			}
			if j, _ := c.Flags().GetBool("json"); j {
				type row struct {
					Item    string `json:"item"`
					Enabled bool   `json:"enabled"`
					State   string `json:"state"`
					Updated string `json:"updated,omitempty"`
					Size    int64  `json:"size"`
					Path    string `json:"path"`
				}
				var rows []row
				for _, e := range cache.Status() {
					r := row{Item: e.Name, Enabled: enabled[e.Name], State: "missing", Size: e.Size, Path: e.Path}
					if e.Present {
						r.State = "fresh"
						if e.Name != "tools" && cache.Stale(e.Name, ttl) {
							r.State = "stale"
						}
						if !e.Updated.IsZero() {
							r.Updated = e.Updated.Format(time.RFC3339)
						}
					}
					rows = append(rows, r)
				}
				enc := json.NewEncoder(c.OutOrStdout())
				enc.SetIndent("", " ")
				return enc.Encode(rows)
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
		}}, func(c *cobra.Command) { c.Flags().Bool("json", false, "JSON output") }),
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
	var latest, asJSON bool
	var sources []string
	cmd := &cobra.Command{
		Use: "search <query>", Short: "Search Scoop, mise (registry/aqua), brew and the OS package manager, with versions",
		Long: "Search Scoop, mise (registry/aqua), brew and the OS package manager, with versions.\n" +
			"GitHub's own repository search is a regular source gated by search.github_min_results\n" +
			"(default 10: run it when the other sources return fewer results; 0 = always; rows show\n" +
			"Source=github, e.g. freelensapp/freelens). Use --source github to force it.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			forceGithub := false
			for _, s := range sources {
				if s == "github" {
					forceGithub = true
				}
			}
			rows := search.Run(c.Context(), cfg, a[0], search.Options{Limit: limit, Latest: latest, GitHub: forceGithub}, logTo(c))
			if len(sources) > 0 {
				keep := map[string]bool{}
				for _, sname := range sources {
					keep[sname] = true
				}
				var f []search.Row
				for _, r := range rows {
					if keep[r.Source] {
						f = append(f, r)
					}
				}
				rows = f
			}
			if asJSON {
				enc := json.NewEncoder(c.OutOrStdout())
				enc.SetIndent("", " ")
				return enc.Encode(rows)
			}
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
	cmd.Flags().StringSliceVar(&sources, "source", nil, "only these sources (scoop,mise,brew,pacman,apt,github,...)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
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
	var check bool
	cmd := &cobra.Command{
		Use: "info <name>", Short: "Show a package across Scoop, brew and mise, with install candidates", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			w := c.OutOrStdout()
			name := a[0]
			shown := false
			if cfg.Scoop.Enabled {
				if es, err := refresh.EnsureScoop(c.Context(), cfg, logTo(c)).Entries(); err == nil {
					for _, e := range es {
						if e.Name == name {
							shown = true
							fmt.Fprintf(w, "scoop/%s  %s  %s\n  %s\n  homepage: %s\n", e.Bucket, e.Name, e.Version, e.Desc, e.Homepage)
							for _, n := range append(source.FlagNotes(e.Flags), depNote(e)...) {
								fmt.Fprintf(w, "  - %s\n", n)
							}
						}
					}
				}
			}
			if cfg.Brew.Enabled {
				if p, ok := refresh.EnsureBrew(c.Context(), cfg, logTo(c)).Get(name); ok {
					shown = true
					fmt.Fprintf(w, "brew  %s  %s\n  %s\n  homepage: %s\n  upstream: %s\n", p.Name, p.Version, p.Desc, p.Homepage, p.Upstream)
				}
			}
			cands, err := service.Candidates(c.Context(), cfg, name, check, logTo(c))
			if err != nil {
				if shown {
					return nil
				}
				return err
			}
			fmt.Fprintln(w, "\ncandidates:")
			printCandidates(c, cands)
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "also check GitHub releases for matching assets (network)")
	return cmd
}

func depNote(e source.ScoopEntry) []string {
	if len(e.Depends) == 0 {
		return nil
	}
	return []string{"depends on " + strings.Join(e.Depends, ", ") + " (installed automatically)"}
}
