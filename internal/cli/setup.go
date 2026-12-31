package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/BBDXF/oh-my-mise/internal/archive"
	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/netx"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/plugins"
	"github.com/spf13/cobra"
)

func setupCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use: "setup", Short: "Install the portable mise and the bundled plugins into the portable home",
		RunE: func(c *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			w := c.OutOrStdout()
			if err := os.MkdirAll(config.Home(), 0o755); err != nil {
				return err
			}
			if cfg.Net.Mirrors {
				if err := applyMirrors(c, cfg, false); err != nil {
					fmt.Fprintln(w, "warning:", err)
				}
			}
			bin, err := mise.Find(cfg)
			if err != nil || force {
				rewrite := func(s string) string { return s }
				if cfg.Net.Mirrors {
					if res, ok := netx.LoadResult(); ok {
						best := netx.Usable(res, cfg.Net.MirrorMax)
						rewrite = func(s string) string { return netx.Rewrite(cfg.Net, best, s) }
					}
				}
				bin, err = mise.Setup(c.Context(), cfg, rewrite, func(f string, a ...any) { fmt.Fprintf(w, f+"\n", a...) })
				if err != nil {
					return err
				}
			}
			fmt.Fprintln(w, "mise:", bin)
			if cfg.Scoop.Enabled {
				dest := filepath.Join(config.Home(), "plugins", "mise-scoop")
				if err := plugins.Install("mise-scoop", dest); err != nil {
					return err
				}
				m, err := mise.Command(c.Context(), cfg, "plugins", "link", "--force", "scoop", dest)
				if err != nil {
					return err
				}
				if out, err := m.CombinedOutput(); err != nil {
					return fmt.Errorf("link scoop plugin: %v: %s", err, out)
				}
				fmt.Fprintln(w, "plugin: scoop ->", dest)
			}
			// build every enabled cache up front: scoop buckets + index, brew index, mirrors, hosts
			fmt.Fprintln(w, "building caches (omm cache status to inspect):")
			if err := refresh.Run(c.Context(), cfg, nil, false, logTo(c)); err != nil {
				fmt.Fprintln(w, "warning:", err, "(retry with `omm update`)")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "re-download mise even if present")
	return cmd
}

func miseCmd() *cobra.Command {
	return &cobra.Command{
		Use: "mise [args...]", Short: "Run the portable mise (isolated dirs, config-derived env)",
		DisableFlagParsing: true,
		RunE: func(c *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			m, err := mise.Command(c.Context(), cfg, args...)
			if err != nil {
				return err
			}
			m.Stdin, m.Stdout, m.Stderr = os.Stdin, os.Stdout, os.Stderr
			if err := m.Run(); err != nil {
				if ee, ok := err.(*exec.ExitError); ok {
					os.Exit(ee.ExitCode())
				}
				return err
			}
			return nil
		},
	}
}

func doctorCmd() *cobra.Command {
	return &cobra.Command{
		Use: "doctor", Short: "Check portable home, mise, config and network state",
		RunE: func(c *cobra.Command, _ []string) error {
			w := c.OutOrStdout()
			cfg, err := config.Load()
			fmt.Fprintf(w, "home:   %s\nconfig: %s", config.Home(), config.Path())
			if err != nil {
				fmt.Fprintf(w, "  ERROR: %v\n", err)
			} else if _, e := os.Stat(config.Path()); e != nil {
				fmt.Fprintln(w, "  (absent, using defaults)")
			} else {
				fmt.Fprintln(w, "  ok")
			}
			if bin, err := mise.Find(cfg); err != nil {
				fmt.Fprintln(w, "mise:   NOT FOUND (run `omm setup`)")
			} else {
				out, _ := exec.CommandContext(c.Context(), bin, "--version").Output()
				fmt.Fprintf(w, "mise:   %s  %s", bin, out)
			}
			fmt.Fprintf(w, "net:    mirrors=%v hosts_ip=%v\n", cfg.Net.Mirrors, cfg.Net.HostsIP)
			if _, e := os.Stat(netx.MiseConfFile()); e == nil {
				fmt.Fprintln(w, "        url_replacements active:", netx.MiseConfFile())
			}
			fmt.Fprintf(w, "scoop:  enabled=%v buckets=%v\n", cfg.Scoop.Enabled, cfg.Scoop.Buckets)
			return nil
		},
	}
}

func extractCmd() *cobra.Command {
	var extractDir string
	cmd := &cobra.Command{
		Use:   "extract <archive> <dest>",
		Short: "Built-in extractor (7z incl. SFX, zip, tar, gz, bz2, xz, zst, rar); used by the mise-scoop plugin",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, a []string) error {
			cfg := config.MustLoad()
			archive.ResolveSevenZip = func() (string, error) {
				return refresh.SevenZip(c.Context(), cfg, false, logTo(c))
			}
			return archive.Extract(a[0], a[1], extractDir)
		},
	}
	cmd.Flags().StringVar(&extractDir, "extract-dir", "", "only extract this subdirectory of the archive and hoist it into <dest>")
	return cmd
}
