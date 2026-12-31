package archive

import (
	"fmt"
	"os/exec"
	"strings"
)

// ResolveSevenZip, when set, provides a 7-Zip executable (the CLI wires it to the downloader in package
// sevenzip). Without it only a 7zz/7z/7za on PATH can be used.
var ResolveSevenZip func() (string, error)

// extractExternal handles what the Go extractor cannot read (NSIS installers, cab, iso, wim, ...).
func extractExternal(src, dest string) error {
	var exe string
	var rerr error
	if ResolveSevenZip != nil {
		exe, rerr = ResolveSevenZip()
	}
	if exe == "" {
		for _, n := range []string{"7zz", "7z", "7za"} {
			if p, err := exec.LookPath(n); err == nil {
				exe = p
				break
			}
		}
	}
	if exe == "" {
		if rerr != nil {
			return fmt.Errorf("no 7-Zip available: %w", rerr)
		}
		return fmt.Errorf("no 7-Zip available (install 7zz/7z, or run `omm setup` to download it)")
	}
	out, err := exec.Command(exe, "x", src, "-o"+dest, "-xr!*.nsis", "-y").CombinedOutput()
	if err != nil {
		return fmt.Errorf("7-Zip failed: %v: %s", err, tail(string(out)))
	}
	return nil
}

func tail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 400 {
		return "..." + s[len(s)-400:]
	}
	return s
}
