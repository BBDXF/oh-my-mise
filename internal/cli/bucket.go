package cli

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/BBDXF/oh-my-mise/internal/cache"
	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/source"
	"github.com/spf13/cobra"
)

func bucketCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "bucket", Short: "Manage Scoop buckets (config scoop.buckets / scoop.extra_buckets)"}
	cmd.AddCommand(
		&cobra.Command{Use: "list", Short: "List enabled buckets with manifest counts", RunE: func(c *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			counts := map[string]int{}
			if es, err := source.NewScoop(cfg.Scoop.Buckets, cfg.Scoop.ExtraBuckets, nil).Entries(); err == nil {
				for _, e := range es {
					counts[e.Bucket]++
				}
			}
			tw := tabwriter.NewWriter(c.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "BUCKET\tREPO\tMANIFESTS")
			for _, b := range source.NewScoop(cfg.Scoop.Buckets, cfg.Scoop.ExtraBuckets, nil).Buckets {
				fmt.Fprintf(tw, "%s\t%s\t%d\n", b.Name, b.Repo, counts[b.Name])
			}
			return tw.Flush()
		}},
		&cobra.Command{Use: "known", Short: "List the well-known buckets", Run: func(c *cobra.Command, _ []string) {
			var n []string
			for k := range source.KnownBuckets {
				n = append(n, k)
			}
			sort.Strings(n)
			for _, k := range n {
				fmt.Fprintf(c.OutOrStdout(), "%-14s %s\n", k, source.KnownBuckets[k])
			}
		}},
		&cobra.Command{Use: "add <name> [owner/repo]", Short: "Enable a known bucket, or add a custom one", Args: cobra.RangeArgs(1, 2), RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			if err := addBucket(&cfg, a[0], a[1:]); err != nil {
				return err
			}
			if err := cfg.Save(); err != nil {
				return err
			}
			fmt.Fprintf(c.OutOrStdout(), "bucket %s enabled; downloading ...\n", a[0])
			return refresh.Run(c.Context(), cfg, []string{"scoop"}, true, logTo(c))
		}},
		&cobra.Command{Use: "rm <name>", Aliases: []string{"remove"}, Short: "Disable a bucket and delete its cache", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			if !removeBucket(&cfg, a[0]) {
				return fmt.Errorf("bucket %q is not enabled", a[0])
			}
			if err := cfg.Save(); err != nil {
				return err
			}
			_ = os.RemoveAll(cache.Path("scoop") + "/buckets/" + a[0])
			s := refresh.Scoop(cfg)
			if err := s.Reindex(); err != nil {
				fmt.Fprintln(c.ErrOrStderr(), "note:", err)
			}
			fmt.Fprintf(c.OutOrStdout(), "bucket %s removed\n", a[0])
			return nil
		}},
	)
	return cmd
}

// addBucket enables a known bucket by name, or registers a custom one (name + owner/repo).
func addBucket(cfg *config.Config, name string, repo []string) error {
	if len(repo) == 0 {
		if _, ok := source.KnownBuckets[name]; !ok {
			return fmt.Errorf("%q is not a known bucket (see `omm bucket known`); give the repo: omm bucket add %s owner/repo", name, name)
		}
		for _, b := range cfg.Scoop.Buckets {
			if b == name {
				return nil
			}
		}
		cfg.Scoop.Buckets = append(cfg.Scoop.Buckets, name)
		return nil
	}
	if !strings.Contains(repo[0], "/") || strings.Count(repo[0], "/") != 1 {
		return fmt.Errorf("repo must look like owner/repo, got %q", repo[0])
	}
	if cfg.Scoop.ExtraBuckets == nil {
		cfg.Scoop.ExtraBuckets = map[string]string{}
	}
	cfg.Scoop.ExtraBuckets[name] = repo[0]
	return nil
}

func removeBucket(cfg *config.Config, name string) bool {
	found := false
	var keep []string
	for _, b := range cfg.Scoop.Buckets {
		if b == name {
			found = true
			continue
		}
		keep = append(keep, b)
	}
	cfg.Scoop.Buckets = keep
	if _, ok := cfg.Scoop.ExtraBuckets[name]; ok {
		delete(cfg.Scoop.ExtraBuckets, name)
		found = true
	}
	return found
}
