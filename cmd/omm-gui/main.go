// omm-gui is the double-click entry point: the same GUI as `omm gui`, without a console window on Windows
// (build with -ldflags "-H=windowsgui").
package main

import (
	"os"

	"github.com/BBDXF/oh-my-mise/internal/cli"
)

func main() {
	if err := cli.RunGUI(func(string, ...any) {}); err != nil {
		os.Exit(1)
	}
}
