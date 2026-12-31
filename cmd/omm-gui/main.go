// omm-gui is the double-click entry point: the same GUI as `omm gui`, without a console window on Windows
// (build with -ldflags "-H=windowsgui"). `omm-gui --window <url>` only shows the window; the plain `omm` on
// Linux uses it that way, so only omm-gui links against the system web view.
package main

import (
	"os"

	"github.com/BBDXF/oh-my-mise/internal/cli"
	"github.com/BBDXF/oh-my-mise/internal/gui"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--window" {
		if err := gui.Window(os.Args[2]); err != nil {
			os.Exit(1)
		}
		return
	}
	if err := cli.RunGUI(func(string, ...any) {}); err != nil {
		os.Exit(1)
	}
}
