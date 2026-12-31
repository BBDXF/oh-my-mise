package source

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/cache"
	yaml "go.yaml.in/yaml/v3"
)

// DefaultAquaRegistry is the aqua-registry index (MIT). mise's `aqua:` backend installs from it, but mise's
// own registry only has short names for a part of it; this index makes the rest searchable.
const DefaultAquaRegistry = "https://raw.githubusercontent.com/aquaproj/aqua-registry/main/registry.yaml"

// AquaPkg is the compact entry kept in the cache.
type AquaPkg struct {
	ID      string   `json:"id"`             // aqua package id: "owner/repo" (or the explicit name)
	Repo    string   `json:"repo"`           // short name (repo name)
	Type    string   `json:"type,omitempty"` // github_release | http (http packages have no GitHub release to ask for a version)
	Desc    string   `json:"desc,omitempty"`
	Aliases []string `json:"aliases,omitempty"`
}

type Aqua struct {
	URL     string
	Path    string
	Rewrite func(string) string
	cache   []AquaPkg
}

func NewAqua(url string, rewrite func(string) string) *Aqua {
	if url == "" {
		url = DefaultAquaRegistry
	}
	return &Aqua{URL: url, Rewrite: rewrite, Path: filepath.Join(cache.Path("aqua"), "index.json")}
}

func (a *Aqua) Name() string { return "aqua" }

type aquaYAML struct {
	Packages []struct {
		Type        string `yaml:"type"`
		RepoOwner   string `yaml:"repo_owner"`
		RepoName    string `yaml:"repo_name"`
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
		Aliases     []struct {
			Name string `yaml:"name"`
		} `yaml:"aliases"`
	} `yaml:"packages"`
}

// ParseAquaRegistry reduces registry.yaml to the packages mise's aqua backend can install by id.
func ParseAquaRegistry(data []byte) ([]AquaPkg, error) {
	var y aquaYAML
	if err := yaml.Unmarshal(data, &y); err != nil {
		return nil, err
	}
	var out []AquaPkg
	for _, p := range y.Packages {
		if p.Type != "github_release" && p.Type != "http" {
			continue
		}
		id, short := p.Name, p.RepoName
		if p.RepoOwner != "" && p.RepoName != "" {
			if id == "" {
				id = p.RepoOwner + "/" + p.RepoName
			}
		}
		if id == "" {
			continue
		}
		if short == "" {
			short = id[strings.LastIndex(id, "/")+1:]
		}
		e := AquaPkg{ID: id, Repo: short, Desc: p.Description}
		for _, al := range p.Aliases {
			e.Aliases = append(e.Aliases, al.Name)
		}
		out = append(out, e)
	}
	if len(out) < 500 {
		return nil, fmt.Errorf("aqua registry looks truncated (%d packages)", len(out))
	}
	return out, nil
}

func (a *Aqua) Update(ctx context.Context) error {
	url := a.URL
	if a.Rewrite != nil {
		url = a.Rewrite(url)
	}
	tmp := a.Path + ".src"
	var parsed []AquaPkg
	if err := fetchTo(ctx, url, tmp, func(b []byte) (err error) { parsed, err = ParseAquaRegistry(b); return }); err != nil {
		return err
	}
	_ = os.Remove(tmp)
	data, _ := json.Marshal(parsed)
	if err := writeAtomic(a.Path, data); err != nil {
		return err
	}
	a.cache = nil
	return cache.Touch("aqua")
}

func (a *Aqua) load() ([]AquaPkg, error) {
	if a.cache != nil {
		return a.cache, nil
	}
	data, err := os.ReadFile(a.Path)
	if err != nil {
		return nil, fmt.Errorf("aqua index not downloaded (run `omm update aqua`): %w", err)
	}
	return a.cache, json.Unmarshal(data, &a.cache)
}

func aquaPackage(p AquaPkg) Package {
	return Package{Source: "aqua", Name: "aqua:" + p.ID, Desc: p.Desc, Raw: p}
}

func (a *Aqua) Search(_ context.Context, q string, limit int) ([]Package, error) {
	ps, err := a.load()
	if err != nil {
		return nil, err
	}
	return rankPackages(len(ps), func(i int) (string, string, Package) {
		return ps[i].Repo, ps[i].Desc, aquaPackage(ps[i])
	}, q, limit), nil
}

// Lookup returns every package whose short name or alias equals name (case-insensitive).
func (a *Aqua) Lookup(name string) []Package {
	ps, err := a.load()
	if err != nil {
		return nil
	}
	var out []Package
	for _, p := range ps {
		hit := strings.EqualFold(p.Repo, name)
		for _, al := range p.Aliases {
			hit = hit || strings.EqualFold(al, name)
		}
		if hit {
			out = append(out, aquaPackage(p))
		}
	}
	return out
}
