// Package cli wires the command tree. Commands stay thin; logic lives in internal/*.
package cli

import (
	"fmt"
	"os"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/spf13/cobra"
)

func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "omm",
		Short:         "oh-my-mise: a friendlier mise with more sources and optional China-env network helpers",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().Bool("standalone", false, "ignore a running daemon and do everything in this process (same as OMM_STANDALONE=1)")
	root.PersistentPreRun = func(c *cobra.Command, _ []string) {
		if v, _ := c.Flags().GetBool("standalone"); v {
			os.Setenv("OMM_STANDALONE", "1")
		}
	}
	root.AddCommand(
		setupCmd(), updateCmd(), cacheCmd(), bucketCmd(),
		listCmd(), uninstallCmd(), activateCmd(), envCmd(), versionCmd(),
		passthrough("upgrade [spec...]", "Upgrade installed tools (mise upgrade)", "upgrade"),
		passthrough("outdated [spec...]", "Show tools with newer versions (mise outdated)", "outdated"),
		passthrough("which <bin>", "Show which tool provides a binary (mise which)", "which"),
		passthrough("exec <spec>... -- <cmd>", "Run a command with the given tools on PATH (mise exec)", "exec"), searchCmd(), infoCmd(), installCmd(),
		miseCmd(), extractCmd(), configCmd(), netCmd(), doctorCmd(), serveCmd(), daemonCmd(), selfUpdateCmd(), versionsCmd(), selfUninstallCmd(), guiCmd(), pathCmd(),
		&cobra.Command{
			Use: "home", Short: "Print the portable home directory",
			Run: func(c *cobra.Command, _ []string) { fmt.Fprintln(c.OutOrStdout(), config.Home()) },
		},
	)
	return root
}
