// Package plugins embeds the mise plugins so `omm setup` can install them without a separate repo.
package plugins

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed all:mise-scoop
var files embed.FS

// Install writes the embedded plugin named name into dest (replacing it).
func Install(name, dest string) error {
	_ = os.RemoveAll(dest)
	return fs.WalkDir(files, name, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(name, p)
		target := filepath.Join(dest, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := files.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
}
