package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/cache"
	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/resolve"
	"github.com/BBDXF/oh-my-mise/internal/source"
)

// ---- package info ----

type ScoopInfo struct {
	Bucket   string   `json:"bucket"`
	Name     string   `json:"name"`
	Version  string   `json:"version"`
	Desc     string   `json:"desc"`
	Homepage string   `json:"homepage"`
	Notes    []string `json:"notes,omitempty"`
}

type BrewInfo struct {
	Name     string `json:"name"`
	Cask     bool   `json:"cask,omitempty"`
	Version  string `json:"version"`
	Desc     string `json:"desc"`
	Homepage string `json:"homepage"`
	Upstream string `json:"upstream"`
}

type PackageInfo struct {
	Name       string              `json:"name"`
	Scoop      []ScoopInfo         `json:"scoop"`
	Brew       []BrewInfo          `json:"brew"`
	Candidates []resolve.Candidate `json:"candidates"`
	Error      string              `json:"error,omitempty"`
}

// Info shows a package across the indexes plus its install candidates.
func Info(ctx context.Context, cfg config.Config, name string, check bool, logf refresh.Logf) PackageInfo {
	out := PackageInfo{Name: name, Scoop: []ScoopInfo{}, Brew: []BrewInfo{}, Candidates: []resolve.Candidate{}}
	if cfg.Scoop.Enabled {
		if es, err := refresh.EnsureScoop(ctx, cfg, logf).Entries(); err == nil {
			for _, e := range es {
				if e.Name == name {
					notes := source.FlagNotes(e.Flags)
					if len(e.Depends) > 0 {
						notes = append(notes, "depends on "+strings.Join(e.Depends, ", ")+" (installed automatically)")
					}
					out.Scoop = append(out.Scoop, ScoopInfo{e.Bucket, e.Name, e.Version, e.Desc, e.Homepage, notes})
				}
			}
		}
	}
	if cfg.Brew.Enabled {
		b := refresh.EnsureBrew(ctx, cfg, logf)
		if p, ok := b.Get(name); ok {
			out.Brew = append(out.Brew, BrewInfo{Name: p.Name, Version: p.Version, Desc: p.Desc, Homepage: p.Homepage, Upstream: p.Upstream})
		}
		if cfg.Brew.Casks {
			if p, ok := b.GetCask(name); ok {
				out.Brew = append(out.Brew, BrewInfo{Name: p.Name, Cask: true, Version: p.Version, Desc: p.Desc, Homepage: p.Homepage, Upstream: p.Upstream})
			}
		}
	}
	c, err := Candidates(ctx, cfg, name, check, logf)
	if err != nil {
		out.Error = err.Error()
	} else {
		out.Candidates = c
	}
	return out
}

// ---- upgrades ----

type Outdated struct {
	Name      string `json:"name"`
	Requested string `json:"requested"`
	Current   string `json:"current"`
	Latest    string `json:"latest"`
}

// ListOutdated runs `mise outdated --json`.
func ListOutdated(ctx context.Context, cfg config.Config) ([]Outdated, error) {
	m, err := mise.Command(ctx, cfg, "outdated", "--json")
	if err != nil {
		return nil, err
	}
	data, err := m.Output()
	if err != nil {
		return nil, fmt.Errorf("mise outdated: %w", err)
	}
	var raw map[string]struct {
		Requested string `json:"requested"`
		Current   string `json:"current"`
		Latest    string `json:"latest"`
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return []Outdated{}, nil
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	out := []Outdated{}
	for n, v := range raw {
		out = append(out, Outdated{n, v.Requested, v.Current, v.Latest})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ---- buckets ----

type BucketRow struct {
	Name      string `json:"name"`
	Repo      string `json:"repo"`
	Manifests int    `json:"manifests"`
	Known     bool   `json:"known"`
}

func Buckets(cfg config.Config) []BucketRow {
	s := source.NewScoop(cfg.Scoop.Buckets, cfg.Scoop.ExtraBuckets, nil)
	counts := map[string]int{}
	if es, err := s.Entries(); err == nil {
		for _, e := range es {
			counts[e.Bucket]++
		}
	}
	rows := []BucketRow{}
	for _, b := range s.Buckets {
		_, known := source.KnownBuckets[b.Name]
		rows = append(rows, BucketRow{b.Name, b.Repo, counts[b.Name], known})
	}
	return rows
}

// KnownBuckets lists well-known buckets that are not enabled yet.
func KnownBucketsAvailable(cfg config.Config) map[string]string {
	on := map[string]bool{}
	for _, b := range cfg.Scoop.Buckets {
		on[b] = true
	}
	out := map[string]string{}
	for n, r := range source.KnownBuckets {
		if !on[n] {
			out[n] = r
		}
	}
	return out
}

// AddBucket enables a known bucket by name, or registers a custom one (name + owner/repo), in cfg.
func AddBucket(cfg *config.Config, name string, repo []string) error {
	if name == "" || strings.ContainsAny(name, "/\\ ,=") {
		return fmt.Errorf("invalid bucket name %q", name)
	}
	if len(repo) == 0 || repo[0] == "" {
		if _, ok := source.KnownBuckets[name]; !ok {
			return fmt.Errorf("%q is not a known bucket; give the repo: owner/repo", name)
		}
		for _, b := range cfg.Scoop.Buckets {
			if b == name {
				return nil
			}
		}
		cfg.Scoop.Buckets = append(cfg.Scoop.Buckets, name)
		return nil
	}
	if strings.Count(repo[0], "/") != 1 || strings.ContainsAny(repo[0], " ,=") {
		return fmt.Errorf("repo must look like owner/repo, got %q", repo[0])
	}
	if cfg.Scoop.ExtraBuckets == nil {
		cfg.Scoop.ExtraBuckets = map[string]string{}
	}
	cfg.Scoop.ExtraBuckets[name] = repo[0]
	return nil
}

// RemoveBucket disables a bucket in cfg; reports whether it was enabled.
func RemoveBucket(cfg *config.Config, name string) bool {
	found := false
	var keep []string
	for _, b := range cfg.Scoop.Buckets {
		if b == name {
			found = true
			continue
		}
		keep = append(keep, b)
	}
	cfg.Scoop.Buckets = keep
	if _, ok := cfg.Scoop.ExtraBuckets[name]; ok {
		delete(cfg.Scoop.ExtraBuckets, name)
		found = true
	}
	return found
}

// DropBucketCache deletes a removed bucket's files and rebuilds the index from what is left.
func DropBucketCache(cfg config.Config, name string) error {
	_ = os.RemoveAll(filepath.Join(cache.Path("scoop"), "buckets", name))
	return refresh.Scoop(cfg).Reindex()
}

// ---- cache ----

// CleanCaches deletes the named caches (all if none).
func CleanCaches(names ...string) error { return cache.Clean(names...) }
