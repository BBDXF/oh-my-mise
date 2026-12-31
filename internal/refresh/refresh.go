// Package refresh keeps every omm cache up to date with one TTL (config [cache] ttl): mirror ranking,
// hosts, brew index, scoop buckets + index. `omm setup` and `omm update` call Run; search/install call
// the Ensure* helpers, which only refresh stale caches and fall back to the stale copy on failure.
package refresh

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/cache"
	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/netx"
	"github.com/BBDXF/oh-my-mise/internal/sevenzip"
	"github.com/BBDXF/oh-my-mise/internal/source"
)

type Logf func(format string, a ...any)

func (l Logf) p(f string, a ...any) {
	if l != nil {
		l(f, a...)
	}
}

// Rewriter maps our own downloads through the best healthy mirror when net.mirrors is on.
func Rewriter(cfg config.Config) func(string) string {
	if !cfg.Net.Mirrors {
		return nil
	}
	res, ok := netx.LoadResult()
	if !ok {
		return nil
	}
	best := netx.Usable(res, cfg.Net.MirrorMax)
	return func(u string) string { return netx.Rewrite(cfg.Net, best, u) }
}

func Scoop(cfg config.Config) *source.Scoop {
	return source.NewScoop(cfg.Scoop.Buckets, cfg.Scoop.ExtraBuckets, Rewriter(cfg))
}

func Brew(cfg config.Config) *source.Brew {
	b := source.NewBrew(cfg.Brew.API)
	b.Casks = cfg.Brew.Casks
	return b
}

func Aqua(cfg config.Config) *source.Aqua {
	return source.NewAqua(cfg.Aqua.RegistryURL, Rewriter(cfg))
}

func Conda(cfg config.Config) *source.Conda {
	return source.NewConda(cfg.Conda.ChannelURL, Rewriter(cfg))
}

// Enabled lists the cache items that apply to this config, in refresh order
// (mirrors first, so later downloads can use them).
func Enabled(cfg config.Config) []string {
	var n []string
	if cfg.Net.Mirrors {
		n = append(n, "mirrors")
	}
	if cfg.Net.HostsIP {
		n = append(n, "hosts")
	}
	if cfg.Tools.Prefetch {
		n = append(n, "tools")
	}
	if cfg.Brew.Enabled {
		n = append(n, "brew")
	}
	if cfg.Scoop.Enabled {
		n = append(n, "scoop")
	}
	if cfg.Aqua.Enabled {
		n = append(n, "aqua")
	}
	if cfg.Conda.Enabled {
		n = append(n, "conda")
	}
	return n
}

// Run refreshes the named items (all enabled ones if names is empty). Without force, fresh items are skipped.
func Run(ctx context.Context, cfg config.Config, names []string, force bool, logf Logf) error {
	if len(names) == 0 {
		names = Enabled(cfg)
	}
	ttl := cfg.CacheTTL()
	var errs []error
	for _, n := range names {
		t := ttl
		if n == "tools" {
			t = 0 // versioned downloads: only when missing
		}
		if !force && !cache.Stale(n, t) {
			logf.p("%-8s fresh", n)
			continue
		}
		logf.p("%-8s refreshing ...", n)
		var err error
		switch n {
		case "mirrors":
			var res netx.Result
			if res, err = netx.Best(ctx, cfg.Net, ttl, true); err == nil {
				err = netx.ApplyMise(cfg.Net, netx.Usable(res, cfg.Net.MirrorMax))
			}
		case "hosts":
			_, err = netx.FetchHosts(ctx, cfg.Net)
		case "tools":
			_, err = SevenZip(ctx, cfg, force, logf)
		case "brew":
			err = Brew(cfg).Update(ctx)
		case "scoop":
			err = Scoop(cfg).Update(ctx)
		case "aqua":
			err = Aqua(cfg).Update(ctx)
		case "conda":
			err = Conda(cfg).Update(ctx)
		default:
			err = fmt.Errorf("unknown cache item %q (known: %s)", n, strings.Join(cache.Names(), ", "))
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", n, err))
			logf.p("%-8s FAILED: %v", n, err)
		}
	}
	return errors.Join(errs...)
}

// EnsureBrew returns the brew source with a fresh-or-stale-but-usable index.
func EnsureBrew(ctx context.Context, cfg config.Config, logf Logf) *source.Brew {
	b := Brew(cfg)
	_ = b.EnsureFresh(ctx, cfg.CacheTTL(), logf)
	return b
}

// EnsureScoop does the same for the scoop buckets + index.
func EnsureScoop(ctx context.Context, cfg config.Config, logf Logf) *source.Scoop {
	s := Scoop(cfg)
	if cache.Stale("scoop", cfg.CacheTTL()) {
		_, had := os.Stat(cache.Path("scoop"))
		logf.p("refreshing scoop buckets ...")
		if err := s.Update(ctx); err != nil {
			if had == nil {
				logf.p("refresh failed (%v); using the cached buckets", err)
			} else {
				logf.p("scoop: %v", err)
			}
		}
	}
	return s
}

// SevenZip returns the official 7-Zip (downloading it if missing, or always when force).
func SevenZip(ctx context.Context, cfg config.Config, force bool, logf Logf) (string, error) {
	o := sevenzip.Options{URL: cfg.Tools.SevenZipURL, Rewrite: Rewriter(cfg), Logf: logf}
	if force {
		return sevenzip.Install(ctx, o)
	}
	return sevenzip.Ensure(ctx, o)
}

// EnsureAqua / EnsureConda keep their index fresh like the others (a failed refresh keeps the stale copy).
func EnsureAqua(ctx context.Context, cfg config.Config, logf Logf) *source.Aqua {
	a := Aqua(cfg)
	ensure(ctx, "aqua", cfg, logf, a.Update)
	return a
}

func EnsureConda(ctx context.Context, cfg config.Config, logf Logf) *source.Conda {
	c := Conda(cfg)
	ensure(ctx, "conda", cfg, logf, c.Update)
	return c
}

func ensure(ctx context.Context, name string, cfg config.Config, logf Logf, update func(context.Context) error) {
	if !cache.Stale(name, cfg.CacheTTL()) {
		return
	}
	logf.p("refreshing %s index ...", name)
	if err := update(ctx); err != nil {
		logf.p("%s: %v (using the cached index if any)", name, err)
	}
}
