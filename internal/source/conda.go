package source

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/cache"
)

// DefaultCondaChannel is conda-forge; set conda.channel_url to a mirror such as
// https://mirrors.tuna.tsinghua.edu.cn/anaconda/cloud/conda-forge
const DefaultCondaChannel = "https://conda.anaconda.org/conda-forge"

// CondaPkg is the compact entry kept in the cache (from the channel's channeldata.json).
type CondaPkg struct {
	Name    string   `json:"n"`
	Version string   `json:"v"`
	Desc    string   `json:"d,omitempty"`
	Home    string   `json:"h,omitempty"`
	Subdirs []string `json:"s"`
}

type Conda struct {
	Channel string
	Path    string
	Rewrite func(string) string
	cache   []CondaPkg
}

func NewConda(channel string, rewrite func(string) string) *Conda {
	if channel == "" {
		channel = DefaultCondaChannel
	}
	return &Conda{Channel: strings.TrimRight(channel, "/"), Rewrite: rewrite, Path: filepath.Join(cache.Path("conda"), "index.json")}
}

func (c *Conda) Name() string { return "conda" }

// CondaSubdir is the conda platform directory for this machine.
func CondaSubdir(goos, goarch string) string {
	switch goos + "/" + goarch {
	case "linux/amd64":
		return "linux-64"
	case "linux/arm64":
		return "linux-aarch64"
	case "darwin/amd64":
		return "osx-64"
	case "darwin/arm64":
		return "osx-arm64"
	case "windows/amd64":
		return "win-64"
	case "windows/arm64":
		return "win-arm64"
	}
	return ""
}

// ParseChannelData keeps name/version/description/homepage/platforms of every package.
func ParseChannelData(data []byte) ([]CondaPkg, error) {
	var raw struct {
		Packages map[string]struct {
			Version string   `json:"version"`
			Summary string   `json:"summary"`
			Desc    string   `json:"description"`
			Home    string   `json:"home"`
			Subdirs []string `json:"subdirs"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	if len(raw.Packages) < 1000 {
		return nil, fmt.Errorf("channeldata looks truncated (%d packages)", len(raw.Packages))
	}
	out := make([]CondaPkg, 0, len(raw.Packages))
	for n, p := range raw.Packages {
		d := p.Summary
		if d == "" {
			d = firstLine(p.Desc)
		}
		out = append(out, CondaPkg{Name: n, Version: p.Version, Desc: d, Home: p.Home, Subdirs: p.Subdirs})
	}
	return out, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 160 {
		s = s[:160]
	}
	return s
}

func (c *Conda) Update(ctx context.Context) error {
	url := c.Channel + "/channeldata.json"
	if c.Rewrite != nil {
		url = c.Rewrite(url)
	}
	var parsed []CondaPkg
	tmp := c.Path + ".src"
	if err := fetchTo(ctx, url, tmp, func(b []byte) (err error) { parsed, err = ParseChannelData(b); return }); err != nil {
		return err
	}
	_ = os.Remove(tmp)
	data, _ := json.Marshal(parsed)
	if err := writeAtomic(c.Path, data); err != nil {
		return err
	}
	c.cache = nil
	return cache.Touch("conda")
}

// load returns the packages available for this machine (its subdir or noarch).
func (c *Conda) load() ([]CondaPkg, error) {
	if c.cache != nil {
		return c.cache, nil
	}
	data, err := os.ReadFile(c.Path)
	if err != nil {
		return nil, fmt.Errorf("conda index not downloaded (run `omm update conda`): %w", err)
	}
	var all []CondaPkg
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	sub := CondaSubdir(runtime.GOOS, runtime.GOARCH)
	c.cache = all[:0]
	for _, p := range all {
		for _, s := range p.Subdirs {
			if s == sub || s == "noarch" {
				c.cache = append(c.cache, p)
				break
			}
		}
	}
	return c.cache, nil
}

func condaPackage(p CondaPkg) Package {
	return Package{Source: "conda", Name: "conda:" + p.Name, Version: p.Version, Desc: p.Desc, Homepage: p.Home, Raw: p}
}

func (c *Conda) Search(_ context.Context, q string, limit int) ([]Package, error) {
	ps, err := c.load()
	if err != nil {
		return nil, err
	}
	return rankPackages(len(ps), func(i int) (string, string, Package) {
		return ps[i].Name, ps[i].Desc, condaPackage(ps[i])
	}, q, limit), nil
}

// Get returns the exact-name package if it exists for this platform.
func (c *Conda) Get(name string) (Package, bool) {
	ps, err := c.load()
	if err != nil {
		return Package{}, false
	}
	for _, p := range ps {
		if p.Name == name {
			return condaPackage(p), true
		}
	}
	return Package{}, false
}
