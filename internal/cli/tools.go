package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"text/tabwriter"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/daemon"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/service"
	"github.com/spf13/cobra"
)

// Version is set at build time: -ldflags "-X github.com/BBDXF/oh-my-mise/internal/cli.Version=v0.1.0".
var (
	Version = "dev"
	Commit  = ""
)

func versionCmd() *cobra.Command {
	return &cobra.Command{Use: "version", Short: "Print omm and mise versions", RunE: func(c *cobra.Command, _ []string) error {
		fmt.Fprintf(c.OutOrStdout(), "omm %s %s\n", Version, Commit)
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		if bin, err := mise.Find(cfg); err == nil {
			out, _ := exec.CommandContext(c.Context(), bin, "--version").Output()
			fmt.Fprintf(c.OutOrStdout(), "mise %s", out)
		}
		return nil
	}}
}

// runMise runs the portable mise attached to the terminal, propagating its exit code.
func runMise(c *cobra.Command, args ...string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	m, err := mise.Command(c.Context(), cfg, args...)
	if err != nil {
		return err
	}
	m.Stdin, m.Stdout, m.Stderr = os.Stdin, c.OutOrStdout(), os.Stderr
	return m.Run()
}

type miseTool struct {
	Version   string `json:"version"`
	Installed bool   `json:"installed"`
	Active    bool   `json:"active"`
	Source    struct {
		Path string `json:"path"`
	} `json:"source"`
}

func listCmd() *cobra.Command {
	var asJSON, installedOnly bool
	cmd := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List installed / active tools (portable mise)",
		RunE: func(c *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			args := []string{"ls", "--json"}
			if installedOnly {
				args = append(args, "--installed")
			}
			m, err := mise.Command(c.Context(), cfg, args...)
			if err != nil {
				return err
			}
			out, err := m.Output()
			if err != nil {
				return fmt.Errorf("mise ls: %w", err)
			}
			if asJSON {
				fmt.Fprintln(c.OutOrStdout(), string(out))
				return nil
			}
			var tools map[string][]miseTool
			if err := json.Unmarshal(out, &tools); err != nil {
				return err
			}
			names := make([]string, 0, len(tools))
			for n := range tools {
				names = append(names, n)
			}
			sort.Strings(names)
			tw := tabwriter.NewWriter(c.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "TOOL\tVERSION\tINSTALLED\tACTIVE\tCONFIG")
			for _, n := range names {
				for _, v := range tools[n] {
					fmt.Fprintf(tw, "%s\t%s\t%v\t%v\t%s\n", n, v.Version, v.Installed, v.Active, v.Source.Path)
				}
			}
			return tw.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "raw JSON from mise")
	cmd.Flags().BoolVar(&installedOnly, "installed", false, "only installed versions")
	return cmd
}

func uninstallCmd() *cobra.Command {
	var keepConfig, local bool
	return withFlags(&cobra.Command{
		Use: "uninstall <spec>...", Aliases: []string{"rm", "remove"}, Short: "Remove tools from config and delete unused installs",
		Args: cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, a []string) error {
			if dc := daemon.Connect(); dc != nil {
				return dc.Submit(c.Context(), "/api/uninstall", map[string]any{"specs": a, "keep_config": keepConfig, "local": local}, c.OutOrStdout())
			}
			for _, args := range service.UninstallCommands(a, keepConfig, local) {
				if err := runMise(c, args...); err != nil {
					return err
				}
			}
			return nil
		},
	}, func(c *cobra.Command) {
		c.Flags().BoolVar(&keepConfig, "keep-config", false, "only delete the installation, leave the config entry")
		c.Flags().BoolVar(&local, "local", false, "edit the project's mise.toml instead of the global config")
	})
}

func withFlags(c *cobra.Command, f func(*cobra.Command)) *cobra.Command { f(c); return c }

func passthrough(use, short string, miseArgs ...string) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short, DisableFlagParsing: true,
		RunE: func(c *cobra.Command, a []string) error {
			if len(a) > 0 && (a[0] == "-h" || a[0] == "--help") {
				return c.Help()
			}
			return runMise(c, append(append([]string{}, miseArgs...), a...)...)
		},
	}
}

func activateCmd() *cobra.Command {
	return &cobra.Command{
		Use: "activate <bash|zsh|fish|pwsh>", Short: "Print shell code that activates the portable mise (add to your shell rc)",
		Long: "Add to your shell startup file, e.g. in ~/.bashrc:\n  eval \"$(omm activate bash)\"\nPowerShell ($PROFILE):\n  omm activate pwsh | Out-String | Invoke-Expression",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			bin, err := mise.Find(cfg)
			if err != nil {
				return err
			}
			s, err := ActivateScript(a[0], cfg, bin)
			if err != nil {
				return err
			}
			fmt.Fprint(c.OutOrStdout(), s)
			return nil
		},
	}
}

func envCmd() *cobra.Command {
	return &cobra.Command{
		Use: "env", Short: "Print the environment omm adds to mise (KEY=VALUE per line)",
		RunE: func(c *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			for _, kv := range mise.Overrides(cfg) {
				fmt.Fprintln(c.OutOrStdout(), kv)
			}
			return nil
		},
	}
}
