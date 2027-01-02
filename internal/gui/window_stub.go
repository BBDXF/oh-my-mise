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
				return fmt.Errorf("%w: omm-gui failed (%v); ensure the runtime libraries libgtk-3-0 and libwebkit2gtk-4.1-0 are installed", ErrNoNative, rerr)
			}
			return nil
		}
	}
	return fmt.Errorf("%w: omm-gui helper not found next to omm; Linux native window needs the runtime libraries libgtk-3-0 and libwebkit2gtk-4.1-0 plus the omm-gui helper (build it with CGO_ENABLED=1 go build -tags gui -o omm-gui ./cmd/omm-gui after installing libgtk-3-dev libwebkit2gtk-4.1-dev pkg-config, or use a release archive that includes omm-gui)", ErrNoNative)
}
