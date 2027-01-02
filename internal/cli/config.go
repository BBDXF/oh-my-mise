package cli

import (
	"fmt"
	"os"

	"github.com/BBDXF/oh-my-mise/internal/config"
	toml "github.com/pelletier/go-toml/v2"
	"github.com/spf13/cobra"
)

func configCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "config", Short: "View and change the unified config file (all options live here)"}
	cmd.AddCommand(
		&cobra.Command{Use: "path", Short: "Print the config file path", Run: func(c *cobra.Command, _ []string) {
			fmt.Fprintln(c.OutOrStdout(), config.Path())
		}},
		&cobra.Command{Use: "show", Short: "Print the effective config (defaults + file)", RunE: func(c *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			b, _ := toml.Marshal(cfg)
			fmt.Fprint(c.OutOrStdout(), string(b))
			return nil
		}},
		&cobra.Command{Use: "get <key>", Short: "Get a value, e.g. net.mirrors", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			v, err := config.Get(cfg, a[0])
			if err != nil {
				return err
			}
			fmt.Fprintln(c.OutOrStdout(), v)
			return nil
		}},
		&cobra.Command{Use: "set <key> <value>", Short: `Set a value (TOML syntax), e.g. net.mirrors true, scoop.buckets '["main","extras"]'`, Args: cobra.ExactArgs(2), RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			cfg, err = config.Set(cfg, a[0], a[1])
			if err != nil {
				return err
			}
			if err := cfg.Save(); err != nil {
				return err
			}
			notifyDaemonReconcile(c.Context())
			switch {
			case a[0] == "net.mirrors":
				return applyMirrors(c, cfg, cfg.Net.Mirrors)
			case cfg.Net.Mirrors && (a[0] == "net.mirror_manual" || a[0] == "net.rewrite" || a[0] == "net.mirror_max"):
				return applyMirrors(c, cfg, true)
			}
			return nil
		}},
		&cobra.Command{Use: "init", Short: "Write the default config file (keeps an existing one)", RunE: func(c *cobra.Command, _ []string) error {
			if _, err := os.Stat(config.Path()); err == nil {
				fmt.Fprintln(c.OutOrStdout(), "exists:", config.Path())
				return nil
			}
			if err := os.MkdirAll(config.Home(), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(config.Path(), []byte(config.Template), 0o644); err != nil {
				return err
			}
			fmt.Fprintln(c.OutOrStdout(), "wrote", config.Path())
			return nil
		}},
	)
	return cmd
}
