// Package search runs one query over every enabled source and returns uniform rows with the latest
// version we can get: Scoop/brew/system rows carry it from their index; mise registry rows are
// enriched from those indexes by name, and optionally resolved with `mise latest` (Options.Latest).
package search

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/source"
	"github.com/BBDXF/oh-my-mise/internal/system"
)

type Row struct {
	Source  string `json:"source"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Desc    string `json:"desc"`
}

type Options struct {
	Limit  int  // per source
	Latest bool // resolve missing versions of mise rows with `mise latest` (network, slower)
}

func Run(ctx context.Context, cfg config.Config, q string, opt Options, logf refresh.Logf) []Row {
	if opt.Limit <= 0 {
		opt.Limit = 20
	}
	var rows []Row
	var scoop *source.Scoop
	var brew *source.Brew
	if cfg.Scoop.Enabled {
		scoop = refresh.EnsureScoop(ctx, cfg, logf)
		if ps, err := scoop.Search(ctx, q, opt.Limit); err == nil {
			for _, p := range ps {
				rows = append(rows, Row{"scoop", p.Name, p.Version, p.Desc})
			}
		}
	}
	if cfg.Brew.Enabled {
		brew = refresh.EnsureBrew(ctx, cfg, logf)
	}

	// mise registry / aqua / other plugins
	rows = append(rows, miseRows(ctx, cfg, q, opt, scoop != nil, scoop, brew)...)

	if brew != nil {
		if ps, err := brew.Search(ctx, q, opt.Limit); err == nil {
			for _, p := range ps {
				rows = append(rows, Row{"brew", p.Name, p.Version, p.Desc})
			}
		}
	}
	if cfg.Brew.Enabled && cfg.Brew.Casks && brew != nil {
		for _, p := range brew.SearchCasks(q, opt.Limit) {
			rows = append(rows, Row{"brew-cask", p.Name, p.Version, p.Desc})
		}
	}
	if cfg.Aqua.Enabled {
		known := registrySpecs(ctx, cfg) // aqua packages mise already lists under a short name
		if ps, err := refresh.EnsureAqua(ctx, cfg, logf).Search(ctx, q, opt.Limit*2); err == nil {
			n := 0
			for _, p := range ps {
				if known[p.Name] || n >= opt.Limit {
					continue
				}
				n++
				rows = append(rows, Row{"aqua", p.Name, "", p.Desc})
			}
		}
	}
	if cfg.Conda.Enabled {
		if ps, err := refresh.EnsureConda(ctx, cfg, logf).Search(ctx, q, opt.Limit); err == nil {
			for _, p := range ps {
				rows = append(rows, Row{"conda", p.Name, p.Version, p.Desc})
			}
		}
	}
	if cfg.System.Enabled {
		for _, m := range system.Detect(cfg.System.Managers) {
			if pk, err := m.Search(ctx, q, opt.Limit); err == nil {
				for _, p := range pk {
					rows = append(rows, Row{m.Name, p.Name, p.Version, p.Desc})
				}
			}
		}
	}
	return rows
}

func miseRows(ctx context.Context, cfg config.Config, q string, opt Options, haveScoop bool, scoop *source.Scoop, brew *source.Brew) []Row {
	cmd, err := mise.Command(ctx, cfg, "search", q)
	if err != nil {
		return nil
	}
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var rows []Row
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || len(rows) >= opt.Limit {
			continue
		}
		name := f[0]
		if haveScoop && strings.HasPrefix(name, "scoop:") {
			continue // already listed, with versions, from the scoop index
		}
		r := Row{Source: "mise", Name: name}
		// `mise search` prints "<name>  <description> <homepage>"; plugin tools repeat the name
		if d := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), name)); d != name {
			r.Desc = d
		}
		enrich(&r, scoop, brew)
		rows = append(rows, r)
	}
	if opt.Latest {
		resolveLatest(ctx, cfg, rows)
	}
	return rows
}

// enrich fills the version (and a missing description) from the brew then scoop index when the names match.
func enrich(r *Row, scoop *source.Scoop, brew *source.Brew) {
	var p source.Package
	var ok bool
	if brew != nil {
		p, ok = brew.Get(r.Name)
	}
	if !ok && scoop != nil {
		p, ok = scoop.Get(r.Name)
	}
	if !ok {
		return
	}
	r.Version = p.Version
	if r.Desc == "" {
		r.Desc = p.Desc
	}
}

// resolveLatest runs `mise latest <name>` for rows still lacking a version (bounded, 8s each).
func resolveLatest(ctx context.Context, cfg config.Config, rows []Row) {
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i := range rows {
		if rows[i].Version != "" {
			continue
		}
		wg.Add(1)
		go func(r *Row) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			c, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			cmd, err := mise.Command(c, cfg, "latest", r.Name)
			if err != nil {
				return
			}
			if out, err := cmd.Output(); err == nil {
				r.Version = strings.TrimSpace(string(out))
			}
		}(&rows[i])
	}
	wg.Wait()
}

func registrySpecs(ctx context.Context, cfg config.Config) map[string]bool {
	out := map[string]bool{}
	for _, spec := range mise.Registry(ctx, cfg) {
		out[spec] = true
	}
	return out
}
