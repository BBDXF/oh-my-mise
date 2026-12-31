package cli

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/BBDXF/oh-my-mise/internal/archive"
	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/netx"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/service"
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
			return service.Setup(c.Context(), cfg, force, c.OutOrStdout())
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "re-download mise even if present")
	return cmd
}

// execMise runs the portable mise attached to the terminal and exits with its exit code.
func execMise(c *cobra.Command, args []string) error {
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
}

func miseCmd() *cobra.Command {
	return &cobra.Command{
		Use: "mise [args...]", Short: "Run the portable mise (isolated dirs, config-derived env, bundled plugins)",
		DisableFlagParsing: true,
		RunE:               func(c *cobra.Command, args []string) error { return execMise(c, args) },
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
