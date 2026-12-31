//go:build !gui && !windows

package gui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// openWindow without a built-in web view: use the omm-gui helper next to this executable if there is one
// (Linux releases ship it separately so that `omm` itself has no dependency on webkit2gtk).
func openWindow(url, _ string) error {
	exe, err := os.Executable()
	if err == nil {
		helper := filepath.Join(filepath.Dir(exe), "omm-gui")
		if _, serr := os.Stat(helper); serr == nil {
			if rerr := exec.Command(helper, "--window", url).Run(); rerr != nil {
				return fmt.Errorf("%w: omm-gui failed (%v; is libwebkit2gtk-4.1 installed?)", ErrNoNative, rerr)
			}
			return nil
		}
	}
	return fmt.Errorf("%w: this build has no web view", ErrNoNative)
}
