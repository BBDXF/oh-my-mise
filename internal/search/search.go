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
	"github.com/BBDXF/oh-my-mise/internal/githubrepo"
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
	GitHub bool // always include GitHub repository search (last resort)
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
		noVersion := map[string]bool{}
		if ps, err := refresh.EnsureAqua(ctx, cfg, logf).Search(ctx, q, opt.Limit*2); err == nil {
			n := 0
			for _, p := range ps {
				if known[p.Name] || n >= opt.Limit {
					continue
				}
				n++
				rows = append(rows, Row{"aqua", p.Name, "", p.Desc})
				if ap, ok := p.Raw.(source.AquaPkg); ok && ap.Type == "http" {
					noVersion[p.Name] = true // no GitHub release to query
				}
			}
			if cfg.Aqua.Versions {
				aquaVersions(ctx, cfg, rows, noVersion)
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
	// GitHub's own repository search as one of the regular sources, gated by the configured
	// threshold (search.github_min_results): it runs when the query found fewer results in the
	// other sources than that (0 = always; --source github forces it).
	if githubrepo.ShouldSearch(len(rows), cfg.Search.GithubMinResults, opt.GitHub) {
		ghLimit := opt.Limit
		if ghLimit > 10 {
			ghLimit = 10
		}
		repos, err := githubrepo.Search(ctx, cfg.Net, q, ghLimit)
		if err != nil {
			if logf != nil {
				logf("github search: %v", err)
			}
		} else {
			for _, r := range repos {
				if r.Archived {
					continue
				}
				rows = append(rows, Row{Source: "github", Name: r.FullName, Version: "", Desc: r.Description})
			}
		}
	}
	return rows
}

func miseRows(ctx context.Context, cfg config.Config, q string, opt Options, haveScoop bool, scoop *source.Scoop, brew *source.Brew) []Row {
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(q)))
	miseQuery := strings.TrimSpace(q)
	if len(tokens) > 1 {
		// mise search takes a single tool name; query with the most specific token and filter locally.
		miseQuery = tokens[0]
		for _, t := range tokens[1:] {
			if len(t) > len(miseQuery) {
				miseQuery = t
			}
		}
	}
	cmd, err := mise.Command(ctx, cfg, "search", miseQuery)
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
		if !matchesTokens(strings.ToLower(r.Name+" "+r.Desc), tokens) {
			continue
		}
		enrich(&r, scoop, brew)
		rows = append(rows, r)
	}
	if opt.Latest {
		resolveLatest(ctx, cfg, rows)
	}
	return rows
}

// matchesTokens reports whether every whitespace-separated query token appears in text.
func matchesTokens(text string, tokens []string) bool {
	for _, t := range tokens {
		if !strings.Contains(text, t) {
			return false
		}
	}
	return len(tokens) > 0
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

const (
	aquaLookups = 8               // at most this many network lookups per search
	aquaBudget  = 8 * time.Second // and at most this long in total
)

// aquaVersions fills Row.Version of the "aqua" rows: from the version cache when fresh, otherwise (for the
// first aquaLookups rows) with `mise latest aqua:<id>`, concurrently within a time budget. Failures just
// leave the version empty (offline-tolerant); a stale cached value is used when the lookup fails.
func aquaVersions(ctx context.Context, cfg config.Config, rows []Row, skip map[string]bool) {
	ttl := cfg.CacheTTL()
	vc := source.LoadAquaVersions()
	var todo []int
	for i := range rows {
		if rows[i].Source != "aqua" || skip[rows[i].Name] {
			continue
		}
		v, fresh := vc.Get(rows[i].Name, ttl)
		rows[i].Version = v
		if !fresh && len(todo) < aquaLookups {
			todo = append(todo, i)
		}
	}
	if len(todo) == 0 {
		return
	}
	bctx, cancel := context.WithTimeout(ctx, aquaBudget)
	defer cancel()
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for _, i := range todo {
		wg.Add(1)
		go func(r *Row) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			cmd, err := mise.Command(bctx, cfg, "latest", r.Name)
			if err != nil {
				return
			}
			out, err := cmd.Output()
			if v := strings.TrimSpace(string(out)); err == nil && v != "" {
				r.Version = v
				vc.Put(r.Name, v)
			}
		}(&rows[i])
	}
	wg.Wait()
	_ = vc.Save()
}
