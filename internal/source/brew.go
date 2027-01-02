package source

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/cache"
)

// DefaultBrewAPI is the official index; set OMM_BREW_API to a mirror
// (e.g. https://mirrors.ustc.edu.cn/homebrew-bottles/api/formula.json).
const DefaultBrewAPI = "https://formulae.brew.sh/api/formula.json"

// Formula is the subset of the Homebrew formula JSON we use.
type Formula struct {
	Name         string   `json:"name"`
	Desc         string   `json:"desc"`
	Homepage     string   `json:"homepage"`
	Deprecated   bool     `json:"deprecated"`
	Disabled     bool     `json:"disabled"`
	Dependencies []string `json:"dependencies"`
	Versions     struct {
		Stable string `json:"stable"`
	} `json:"versions"`
	URLs struct {
		Stable struct {
			URL string `json:"url"`
		} `json:"stable"`
	} `json:"urls"`
}

// Brew is the Homebrew formula index (discovery only; never installs from brew).
type Brew struct {
	API   string
	Path  string // cache file
	cache []Formula

	// Casks (macOS GUI apps) share the same cache item; CaskAPI is derived from API.
	Casks     bool
	CaskPath  string
	casksData []Formula
}

// caskJSON is the subset of Homebrew's cask.json we use.
type caskJSON struct {
	Token      string   `json:"token"`
	Names      []string `json:"name"`
	Desc       string   `json:"desc"`
	Homepage   string   `json:"homepage"`
	Version    string   `json:"version"`
	URL        string   `json:"url"`
	Deprecated bool     `json:"deprecated"`
	Disabled   bool     `json:"disabled"`
}

// CaskAPI is the cask index next to the formula index (same host/mirror layout).
func (b *Brew) CaskAPI() string { return strings.TrimSuffix(b.API, "formula.json") + "cask.json" }

func (b *Brew) updateCasks(ctx context.Context) error {
	var n int
	err := fetchTo(ctx, b.CaskAPI(), b.CaskPath, func(d []byte) error {
		var cs []caskJSON
		if err := json.Unmarshal(d, &cs); err != nil || len(cs) < 500 {
			return fmt.Errorf("cask index invalid or truncated (%d casks): %v", len(cs), err)
		}
		n = len(cs)
		return nil
	})
	_ = n
	b.casksData = nil
	return err
}

func (b *Brew) loadCasks() []Formula {
	if !b.Casks {
		return nil
	}
	if b.casksData != nil {
		return b.casksData
	}
	data, err := os.ReadFile(b.CaskPath)
	if err != nil {
		return nil
	}
	var cs []caskJSON
	if json.Unmarshal(data, &cs) != nil {
		return nil
	}
	out := make([]Formula, 0, len(cs))
	for _, c := range cs {
		if c.Deprecated || c.Disabled {
			continue
		}
		f := Formula{Name: c.Token, Desc: c.Desc, Homepage: c.Homepage}
		if f.Desc == "" && len(c.Names) > 0 {
			f.Desc = c.Names[0]
		}
		f.Versions.Stable = c.Version
		f.URLs.Stable.URL = c.URL
		out = append(out, f)
	}
	b.casksData = out
	return out
}

func caskPackage(f Formula) Package {
	return Package{Source: "brew-cask", Name: f.Name, Version: f.Versions.Stable, Desc: f.Desc, Homepage: f.Homepage, Upstream: f.URLs.Stable.URL, Raw: f}
}

// GetCask returns an exact-token cask.
func (b *Brew) GetCask(name string) (Package, bool) {
	for _, f := range b.loadCasks() {
		if f.Name == name {
			return caskPackage(f), true
		}
	}
	return Package{}, false
}

// SearchCasks ranks casks like formulae.
func (b *Brew) SearchCasks(q string, limit int) []Package {
	cs := b.loadCasks()
	return rankPackages(len(cs), func(i int) (string, string, Package) { return cs[i].Name, cs[i].Desc, caskPackage(cs[i]) }, q, limit)
}

func NewBrew(api string) *Brew {
	if v := os.Getenv("OMM_BREW_API"); v != "" {
		api = v
	}
	if api == "" {
		api = DefaultBrewAPI
	}
	return &Brew{API: api, Path: filepath.Join(cache.Path("brew"), "formula.json"), CaskPath: filepath.Join(cache.Path("brew"), "cask.json")}
}

func (b *Brew) Name() string { return "brew" }

func (b *Brew) Update(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.API, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("brew index: HTTP %d from %s", resp.StatusCode, b.API)
	}
	if err := os.MkdirAll(filepath.Dir(b.Path), 0o755); err != nil {
		return err
	}
	tmp := b.Path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	// validate before replacing the cache: mirrors sometimes truncate or return empty bodies
	data, err := os.ReadFile(tmp)
	if err != nil {
		return err
	}
	var probe []Formula
	if err := json.Unmarshal(data, &probe); err != nil || len(probe) < 1000 {
		os.Remove(tmp)
		return fmt.Errorf("brew index from %s is invalid or truncated (%d bytes, %d formulae): %v", b.API, len(data), len(probe), err)
	}
	b.cache = nil
	if err := os.Rename(tmp, b.Path); err != nil {
		return err
	}
	if b.Casks {
		if err := b.updateCasks(ctx); err != nil {
			return fmt.Errorf("casks: %w", err)
		}
	}
	return cache.Touch("brew")
}

// EnsureFresh downloads the index if missing or older than ttl (cache.Stale). A failed refresh keeps the
// stale copy; the error is returned only when there is nothing cached at all.
func (b *Brew) EnsureFresh(ctx context.Context, ttl time.Duration, logf func(string, ...any)) error {
	if !cache.Stale("brew", ttl) {
		return nil
	}
	_, had := os.Stat(b.Path)
	if logf != nil {
		logf("refreshing brew index from %s ...", b.API)
	}
	if err := b.Update(ctx); err != nil {
		if had == nil {
			if logf != nil {
				logf("refresh failed (%v); using the cached index", err)
			}
			return nil
		}
		return err
	}
	return nil
}

func (b *Brew) load() ([]Formula, error) {
	if b.cache != nil {
		return b.cache, nil
	}
	data, err := os.ReadFile(b.Path)
	if err != nil {
		return nil, fmt.Errorf("brew index not downloaded (run `omm update`): %w", err)
	}
	var fs []Formula
	if err := json.Unmarshal(data, &fs); err != nil {
		return nil, err
	}
	out := fs[:0]
	for _, f := range fs {
		if !f.Deprecated && !f.Disabled {
			out = append(out, f)
		}
	}
	b.cache = out
	return out, nil
}

func toPackage(f Formula) Package {
	return Package{Source: "brew", Name: f.Name, Version: f.Versions.Stable, Desc: f.Desc,
		Homepage: f.Homepage, Upstream: f.URLs.Stable.URL, Raw: f}
}

// Get returns an exact-name formula.
func (b *Brew) Get(name string) (Package, bool) {
	fs, err := b.load()
	if err != nil {
		return Package{}, false
	}
	for _, f := range fs {
		if f.Name == name {
			return toPackage(f), true
		}
	}
	return Package{}, false
}

// Search ranks exact name > name prefix > name contains > description contains.
func (b *Brew) Search(_ context.Context, q string, limit int) ([]Package, error) {
	fs, err := b.load()
	if err != nil {
		return nil, err
	}
	return rankPackages(len(fs), func(i int) (string, string, Package) {
		return fs[i].Name, fs[i].Desc, toPackage(fs[i])
	}, q, limit), nil
}

// matchAll reports whether every whitespace-separated token of a lower-cased query occurs in text.
func matchAll(text string, tokens []string) bool {
	for _, t := range tokens {
		if !strings.Contains(text, t) {
			return false
		}
	}
	return len(tokens) > 0
}

func rankPackages(n int, at func(i int) (name, desc string, p Package), q string, limit int) []Package {
	q = strings.ToLower(strings.TrimSpace(q))
	tokens := strings.Fields(q)
	if len(tokens) == 0 {
		return nil
	}
	type hit struct {
		p     Package
		score int
	}
	var hits []hit
	for i := 0; i < n; i++ {
		name, desc, p := at(i)
		nl := strings.ToLower(name)
		dl := strings.ToLower(desc)
		s := 0
		switch {
		case nl == q:
			s = 4
		case strings.HasPrefix(nl, q):
			s = 3
		case strings.Contains(nl, q):
			s = 2
		case matchAll(nl, tokens): // multi-word: all tokens in the name (e.g. "fira code" -> fonts-firacode)
			s = 2
		case matchAll(nl+" "+dl, tokens):
			s = 1
		}
		if s > 0 {
			hits = append(hits, hit{p, s})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].p.Name < hits[j].p.Name
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]Package, len(hits))
	for i, h := range hits {
		out[i] = h.p
	}
	return out
}
