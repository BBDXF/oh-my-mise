package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/daemon"
	"github.com/spf13/cobra"
)

// safeToPurge refuses directories that are clearly not an omm data directory.
func safeToPurge(home, userHome string) error {
	h := filepath.Clean(home)
	if h == "" || h == "." || h == string(filepath.Separator) || h == filepath.Clean(userHome) || filepath.Dir(h) == h {
		return fmt.Errorf("refusing to delete %q", home)
	}
	if _, err := os.Stat(filepath.Join(h, "mise")); err != nil {
		if _, err2 := os.Stat(filepath.Join(h, "config.toml")); err2 != nil {
			if _, err3 := os.Stat(filepath.Join(h, "cache")); err3 != nil {
				return fmt.Errorf("%q does not look like an omm data directory (no mise/, config.toml or cache/); delete it yourself", home)
			}
		}
	}
	return nil
}

func selfUninstallCmd() *cobra.Command {
	var purge, yes bool
	cmd := &cobra.Command{
		Use:   "self-uninstall",
		Short: "Undo what omm set up: stop the daemon, remove autostart and PATH changes (--purge also deletes all data)",
		Long: "Stops the daemon, removes the autostart registration and the PATH/shell changes made by `omm path install`.\n" +
			"With --purge it also deletes the data directory (installed tools, caches, config) and, where the OS allows it,\n" +
			"this executable. Without --purge your tools and data stay untouched.",
		RunE: func(c *cobra.Command, _ []string) error {
			w := c.OutOrStdout()
			home := config.Home()
			if purge {
				uh, _ := os.UserHomeDir()
				if err := safeToPurge(home, uh); err != nil {
					return err
				}
				if !yes {
					fmt.Fprintf(w, "This deletes %s (every installed tool, cache and your config). Type yes to continue: ", home)
					line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
					if strings.TrimSpace(line) != "yes" {
						return fmt.Errorf("cancelled")
					}
				}
			}
			if _, ok := daemon.Running(); ok {
				if err := daemon.Stop(); err != nil {
					fmt.Fprintln(w, "daemon:", err)
				} else {
					fmt.Fprintln(w, "daemon stopped")
				}
			}
			if a, err := daemon.CurrentAutostart(); err == nil {
				if err := a.Uninstall(); err != nil {
					fmt.Fprintln(w, "autostart: nothing to remove or not removable:", err)
				} else {
					fmt.Fprintln(w, "autostart removed")
				}
			}
			if err := applyPath(w, false); err != nil {
				fmt.Fprintln(w, "path:", err)
			}
			if !purge {
				fmt.Fprintf(w, "done. Data kept in %s; delete it (and the omm program) yourself, or rerun with --purge.\n", home)
				return nil
			}
			if err := os.RemoveAll(home); err != nil {
				return err
			}
			fmt.Fprintln(w, "deleted", home)
			exe, err := os.Executable()
			if err == nil && runtime.GOOS != "windows" {
				if os.Remove(exe) == nil {
					fmt.Fprintln(w, "deleted", exe)
					return nil
				}
			}
			fmt.Fprintf(w, "delete the program yourself: %s\n", exe)
			return nil
		},
	}
	cmd.Flags().BoolVar(&purge, "purge", false, "also delete the data directory and this executable")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
