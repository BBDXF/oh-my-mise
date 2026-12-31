// Package cli wires the command tree. Commands stay thin; logic lives in internal/*.
package cli

import (
	"fmt"
	"net/http"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/server"
	"github.com/spf13/cobra"
)

func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "omm",
		Short:         "oh-my-mise: a friendlier mise with more sources and optional China-env network helpers",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(
		setupCmd(), updateCmd(), cacheCmd(), bucketCmd(),
		listCmd(), uninstallCmd(), activateCmd(), envCmd(), versionCmd(),
		passthrough("upgrade [spec...]", "Upgrade installed tools (mise upgrade)", "upgrade"),
		passthrough("outdated [spec...]", "Show tools with newer versions (mise outdated)", "outdated"),
		passthrough("which <bin>", "Show which tool provides a binary (mise which)", "which"),
		passthrough("exec <spec>... -- <cmd>", "Run a command with the given tools on PATH (mise exec)", "exec"), searchCmd(), infoCmd(), installCmd(),
		miseCmd(), extractCmd(), configCmd(), netCmd(), doctorCmd(), serveCmd(),
		&cobra.Command{
			Use: "home", Short: "Print the portable home directory",
			Run: func(c *cobra.Command, _ []string) { fmt.Fprintln(c.OutOrStdout(), config.Home()) },
		},
	)
	return root
}

func serveCmd() *cobra.Command {
	var addr string
	c := &cobra.Command{
		Use: "serve", Short: "Start the Web GUI",
		RunE: func(c *cobra.Command, _ []string) error {
			if addr == "" {
				addr = config.MustLoad().Web.Listen
			}
			fmt.Fprintln(c.OutOrStdout(), "listening on http://"+addr)
			return http.ListenAndServe(addr, server.New())
		},
	}
	c.Flags().StringVar(&addr, "addr", "", "listen address (default: web.listen)")
	return c
}
