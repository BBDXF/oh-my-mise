package cli

import (
	"fmt"
	"sort"
	"text/tabwriter"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/service"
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
			if err := service.DropBucketCache(cfg, a[0]); err != nil {
				fmt.Fprintln(c.ErrOrStderr(), "note:", err)
			}
			fmt.Fprintf(c.OutOrStdout(), "bucket %s removed\n", a[0])
			return nil
		}},
	)
	return cmd
}

func addBucket(cfg *config.Config, name string, repo []string) error {
	return service.AddBucket(cfg, name, repo)
}
func removeBucket(cfg *config.Config, name string) bool { return service.RemoveBucket(cfg, name) }
