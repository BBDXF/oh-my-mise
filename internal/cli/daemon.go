package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/daemon"
	"github.com/spf13/cobra"
)

func serveCmd() *cobra.Command {
	var addr string
	c := &cobra.Command{
		Use:   "serve",
		Short: "Run omm in the foreground: Web GUI + API, local proxy (net.hosts_ip), scheduled cache refresh",
		Long: "Runs everything in this process; Ctrl+C stops it and leaves nothing behind. This is also the standalone way\n" +
			"to use the Web GUI. For a background process use `omm daemon start`.",
		RunE: func(c *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			logf := func(f string, a ...any) { fmt.Fprintf(c.ErrOrStderr(), f+"\n", a...) }
			go func() {
				for i := 0; i < 50; i++ {
					if info, ok := daemon.ReadInfo(); ok {
						fmt.Fprintf(c.OutOrStdout(), "open: %s\n", info.LoginURL())
						return
					}
					select {
					case <-ctx.Done():
						return
					case <-sleep100():
					}
				}
			}()
			return daemon.Run(ctx, Version, addr, logf)
		},
	}
	c.Flags().StringVar(&addr, "addr", "", "listen address (default: web.listen)")
	return c
}

func daemonCmd() *cobra.Command {
	d := &cobra.Command{Use: "daemon", Short: "Background daemon (optional): Web GUI, proxy and scheduled refresh without a terminal"}
	d.AddCommand(
		&cobra.Command{Use: "start", Short: "Start the daemon in the background", RunE: func(c *cobra.Command, _ []string) error {
			i, err := daemon.Start()
			if err != nil {
				return err
			}
			fmt.Fprintf(c.OutOrStdout(), "started (pid %d)\nopen: %s\n", i.PID, i.LoginURL())
			return nil
		}},
		&cobra.Command{Use: "stop", Short: "Stop the daemon", RunE: func(c *cobra.Command, _ []string) error {
			if err := daemon.Stop(); err != nil {
				return err
			}
			fmt.Fprintln(c.OutOrStdout(), "stopped")
			return nil
		}},
		&cobra.Command{Use: "status", Short: "Show whether the daemon runs and the URL to open", RunE: func(c *cobra.Command, _ []string) error {
			i, ok := daemon.Running()
			if !ok {
				fmt.Fprintln(c.OutOrStdout(), "not running (CLI works standalone; `omm daemon start` or `omm serve` to start it)")
				return nil
			}
			fmt.Fprintf(c.OutOrStdout(), "running (pid %d, since %s)\nopen: %s\nlog:  %s\n", i.PID, i.Started.Format("2006-01-02 15:04:05"), i.LoginURL(), daemon.LogPath())
			return nil
		}},
		autostartCmd(),
		&cobra.Command{Use: "logs", Short: "Print the daemon log", RunE: func(c *cobra.Command, _ []string) error {
			b, err := os.ReadFile(daemon.LogPath())
			if err != nil {
				return err
			}
			c.OutOrStdout().Write(b)
			return nil
		}},
	)
	return d
}

func sleep100() <-chan time.Time { return time.After(100 * time.Millisecond) }

func autostartCmd() *cobra.Command {
	a := &cobra.Command{Use: "autostart", Short: "Run the daemon at login (per user; nothing is changed unless you run `install`)"}
	plan := func() daemon.Autostart {
		p, err := daemon.CurrentAutostart()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return p
	}
	a.AddCommand(
		&cobra.Command{Use: "print", Short: "Show what `install` would write/run", Run: func(c *cobra.Command, _ []string) {
			p := plan()
			if p.Path != "" {
				fmt.Fprintf(c.OutOrStdout(), "# %s\n", p.Path)
			}
			fmt.Fprintln(c.OutOrStdout(), p.Content)
		}},
		&cobra.Command{Use: "install", Short: "Register omm to start at login (systemd user unit / launchd agent / scheduled task)", RunE: func(c *cobra.Command, _ []string) error {
			if err := plan().Install(); err != nil {
				return err
			}
			fmt.Fprintln(c.OutOrStdout(), "autostart installed; remove it with `omm daemon autostart uninstall`")
			return nil
		}},
		&cobra.Command{Use: "uninstall", Short: "Remove the autostart registration", RunE: func(c *cobra.Command, _ []string) error {
			return plan().Uninstall()
		}},
	)
	return a
}
