// Package cli wires the command tree. Commands stay thin; logic lives in internal/*.
package cli

import (
	"fmt"
	"net/http"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/server"
	"github.com/spf13/cobra"
)

func stub(use, short string) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short,
		RunE: func(c *cobra.Command, _ []string) error {
			return fmt.Errorf("%s: not implemented yet", c.CommandPath())
		},
	}
}

func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "omm",
		Short:         "oh-my-mise: a friendlier mise with more sources and optional China-env network helpers",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(
		stub("search <query>", "Search across mise/aqua/scoop/brew indexes"),
		stub("info <name>", "Show a package and its mise install candidates"),
		stub("install <name>", "Resolve candidates, ask for confirmation, then install via mise"),
		stub("update", "Refresh source indexes"),
		stub("mise [args...]", "Run the portable mise (isolated dirs)"),
		stub("doctor", "Check portable home, mise binary, sources, network"),
		netCmd(), serveCmd(),
	)
	root.AddCommand(&cobra.Command{
		Use: "home", Short: "Print the portable home directory",
		Run: func(c *cobra.Command, _ []string) { fmt.Fprintln(c.OutOrStdout(), config.Home()) },
	})
	return root
}

func netCmd() *cobra.Command {
	n := &cobra.Command{Use: "net", Short: "Optional China-env network helpers (off by default)"}
	n.AddCommand(
		stub("status", "Show enabled helpers and current best mirrors"),
		stub("probe", "Refresh and health-check mirror/hosts lists"),
		stub("enable <mirrors|hosts>", "Enable a helper"),
		stub("disable <mirrors|hosts>", "Disable a helper"),
		stub("proxy", "Run the local CONNECT proxy with GitHub IP override"),
	)
	return n
}

func serveCmd() *cobra.Command {
	var addr string
	c := &cobra.Command{
		Use: "serve", Short: "Start the Web GUI",
		RunE: func(c *cobra.Command, _ []string) error {
			fmt.Fprintln(c.OutOrStdout(), "listening on http://"+addr)
			return http.ListenAndServe(addr, server.New())
		},
	}
	c.Flags().StringVar(&addr, "addr", "127.0.0.1:7788", "listen address")
	return c
}
