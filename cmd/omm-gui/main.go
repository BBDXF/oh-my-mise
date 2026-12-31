// omm-gui is the double-click entry point.
//
//	omm-gui                 tray icon + the window (closing the window keeps the tray; "退出" stops everything)
//	omm-gui --no-tray       window only, like `omm gui` (exits with the window)
//	omm-gui --window <url>  only show the window (used by the tray and by `omm gui` on Linux, so that only
//	                        omm-gui links against the system web view)
//
// On Windows build with -ldflags "-H=windowsgui" for no console window.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/BBDXF/oh-my-mise/internal/cli"
	"github.com/BBDXF/oh-my-mise/internal/gui"
	"github.com/BBDXF/oh-my-mise/internal/tray"
)

func main() {
	args := os.Args[1:]
	switch {
	case len(args) == 2 && args[0] == "--window":
		if err := gui.Window(args[1]); err != nil {
			os.Exit(1)
		}
	case len(args) == 1 && args[0] == "--no-tray":
		if err := cli.RunGUI(func(string, ...any) {}); err != nil {
			os.Exit(1)
		}
	default:
		if !tray.Available() { // no tray host on this desktop: act like a plain window
			if err := cli.RunGUI(func(string, ...any) {}); err != nil {
				os.Exit(1)
			}
			return
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := tray.Run(ctx, tray.Options{Version: cli.Version, OpenOnStart: true, Logf: func(string, ...any) {}}); err != nil {
			os.Exit(1)
		}
	}
}
