package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/BBDXF/oh-my-mise/internal/gui"
	"github.com/spf13/cobra"
)

// RunGUI is shared by `omm gui` and the windowless omm-gui executable.
func RunGUI(logf func(string, ...any)) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return gui.Run(ctx, Version, logf)
}

func guiCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "gui",
		Short: "Open the Web GUI in a native window (default browser if this build has no web view)",
		Long: "Uses a running daemon if there is one; otherwise serves in-process while the window is open and leaves nothing behind.\n" +
			"Native window: Windows (WebView2), Linux/macOS when built with `-tags gui`.",
		RunE: func(c *cobra.Command, _ []string) error {
			return RunGUI(func(f string, a ...any) { fmt.Fprintf(c.ErrOrStderr(), f+"\n", a...) })
		},
	}
}
