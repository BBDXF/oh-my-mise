package service

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/netx"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/plugins"
)

// Setup installs the portable mise (unless present), links the bundled scoop plugin and builds every
// enabled cache. Progress goes to w.
func Setup(ctx context.Context, cfg config.Config, force bool, w io.Writer) error {
	if err := os.MkdirAll(config.Home(), 0o755); err != nil {
		return err
	}
	if cfg.Net.Mirrors {
		if err := ApplyMirrors(ctx, cfg, false, w); err != nil {
			fmt.Fprintln(w, "warning:", err)
		}
	}
	bin, err := mise.Find(cfg)
	if err != nil || force {
		rewrite := func(s string) string { return s }
		if cfg.Net.Mirrors {
			if res, ok := netx.LoadResult(); ok {
				best := netx.Usable(res, cfg.Net.MirrorMax)
				rewrite = func(s string) string { return netx.Rewrite(cfg.Net, best, s) }
			}
		}
		bin, err = mise.Setup(ctx, cfg, rewrite, func(f string, a ...any) { fmt.Fprintf(w, f+"\n", a...) })
		if err != nil {
			return err
		}
	}
	fmt.Fprintln(w, "mise:", bin)
	if cfg.Scoop.Enabled {
		dest := filepath.Join(config.Home(), "plugins", "mise-scoop")
		if err := plugins.Install("mise-scoop", dest); err != nil {
			return err
		}
		m, err := mise.Command(ctx, cfg, "plugins", "link", "--force", "scoop", dest)
		if err != nil {
			return err
		}
		if out, err := m.CombinedOutput(); err != nil {
			return fmt.Errorf("link scoop plugin: %v: %s", err, out)
		}
		fmt.Fprintln(w, "plugin: scoop ->", dest)
	}
	fmt.Fprintln(w, "building caches (omm cache status to inspect):")
	if err := refresh.Run(ctx, cfg, nil, false, func(f string, a ...any) { fmt.Fprintf(w, f+"\n", a...) }); err != nil {
		fmt.Fprintln(w, "warning:", err, "(retry with `omm update`)")
	}
	return nil
}
