// Package service holds the operations shared by the CLI and the daemon's HTTP API.
package service

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/githubrepo"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/resolve"
	"github.com/BBDXF/oh-my-mise/internal/source"
	"github.com/BBDXF/oh-my-mise/internal/system"
)

// Candidates builds the install-candidate list for a name from every available source.
func Candidates(ctx context.Context, cfg config.Config, name string, check bool, logf refresh.Logf) ([]resolve.Candidate, error) {
	// explicit backend spec: used as-is
	if i := strings.Index(name, ":"); i > 0 {
		return []resolve.Candidate{{Spec: name, Backend: name[:i], Confidence: 100, Supported: true, Notes: []string{"explicit spec"}}}, nil
	}
	var out []resolve.Candidate
	reg := mise.Registry(ctx, cfg)
	if spec, ok := reg[name]; ok {
		out = append(out, resolve.Candidate{Spec: name, Backend: "registry", Confidence: 95, Supported: true, Notes: []string{"mise registry (" + spec + ")"}})
	}
	if cfg.Scoop.Enabled {
		if p, ok := refresh.EnsureScoop(ctx, cfg, logf).Get(name); ok {
			out = append(out, scoopCandidate(cfg, p))
		}
	}
	if p, ok := brewGet(ctx, cfg, name, logf); ok {
		r := &resolve.BrewResolver{Registry: reg}
		if check {
			r.ReleaseCheck = resolve.GitHubReleaseCheck
		}
		bc, err := r.Resolve(ctx, p)
		if err != nil {
			return nil, err
		}
		for _, cd := range bc {
			dup := false
			for _, e := range out {
				if e.Spec == cd.Spec {
					dup = true
				}
			}
			if !dup {
				cd.Notes = append([]string{"via brew index upstream"}, cd.Notes...)
				out = append(out, cd)
			}
		}
	}
	if cfg.Brew.Enabled && cfg.Brew.Casks {
		if p, ok := refresh.EnsureBrew(ctx, cfg, logf).GetCask(name); ok {
			cands, err := (&resolve.BrewResolver{Registry: reg}).Resolve(ctx, p)
			if err == nil {
				for _, cd := range cands {
					cd.Notes = append([]string{"Homebrew cask"}, cd.Notes...)
					cd.Confidence = min(cd.Confidence, 45)
					out = append(out, cd)
				}
			}
		}
	}
	if cfg.Aqua.Enabled {
		regSpecs := map[string]bool{}
		for _, v := range reg {
			regSpecs[v] = true
		}
		for _, p := range refresh.EnsureAqua(ctx, cfg, logf).Lookup(name) {
			if regSpecs[p.Name] {
				continue // already offered through the mise registry
			}
			out = append(out, resolve.Candidate{Spec: p.Name, Backend: "aqua", Confidence: 75, Supported: true,
				Notes: []string{"aqua-registry package (installed by mise's aqua backend)"}})
		}
	}
	if cfg.Conda.Enabled {
		if p, ok := refresh.EnsureConda(ctx, cfg, logf).Get(name); ok {
			out = append(out, resolve.Candidate{Spec: p.Name, Backend: "conda", Confidence: 55, Supported: true,
				Notes: []string{"conda-forge " + p.Version + "; installed with its dependencies into an isolated environment"}})
		}
	}
	if cfg.System.Enabled {
		for _, m := range system.Detect(cfg.System.Managers) {
			pk, err := m.Search(ctx, name, 0)
			if err != nil {
				continue
			}
			for _, p := range system.Exact(pk, name) {
				out = append(out, resolve.Candidate{Backend: "system:" + m.Name, Confidence: 20, Supported: false,
					Command: m.InstallCommand(p.Name), Notes: []string{"OS package manager (" + m.Name + "): " + p.Desc}})
			}
		}
	}
	// GitHub's repository search as one of the regular sources, gated by the threshold
	// (search.github_min_results): run it when the other sources produced fewer candidates
	// than that (0 = always). Candidates install through mise's github backend.
	localEmpty := len(out) == 0 // release-asset checks are only done when GitHub is the only source
	if githubrepo.ShouldSearch(len(out), cfg.Search.GithubMinResults, false) {
		repos, err := githubrepo.Search(ctx, cfg.Net, name+" in:name", 5)
		if err == nil {
			for _, r := range repos {
				if r.Archived {
					continue
				}
				spec := "github:" + r.FullName
				dup := false
				for _, e := range out {
					if e.Spec == spec {
						dup = true
						break
					}
				}
				if dup {
					continue
				}
				cd := resolve.Candidate{Spec: spec, Backend: "github", Confidence: 60, Supported: true,
					Notes: []string{"GitHub repository search"}}
				if strings.EqualFold(r.Name(), name) {
					cd.Confidence = 80
					cd.Notes = append([]string{"repository name matches exactly"}, cd.Notes...)
				}
				if check && localEmpty {
					if has, err := resolve.GitHubReleaseCheck(ctx, ownerOf(r.FullName), r.Name()); err == nil {
						if has {
							cd.Confidence, cd.Notes = max(cd.Confidence, 70), []string{"latest release has an asset for this OS/arch"}
						} else {
							cd.Confidence, cd.Supported = 10, false
							cd.Notes = []string{"no prebuilt release asset for this OS/arch (source-only?)"}
						}
					}
				}
				out = append(out, cd)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%q not found in mise registry, Scoop or brew index (GitHub search also found nothing; try `omm update`, or pass an explicit spec like github:owner/repo)", name)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && better(out[j], out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

// scoopCandidate describes a Scoop package, including what installing it involves.
func scoopCandidate(cfg config.Config, p source.Package) resolve.Candidate {
	e := p.Raw.(source.ScoopEntry)
	cd := resolve.Candidate{Spec: "scoop:" + p.Name, Backend: "scoop", Confidence: 90, Supported: true,
		Notes: []string{fmt.Sprintf("Scoop bucket %s, latest %s", e.Bucket, e.Version)}}
	cd.Notes = append(cd.Notes, source.FlagNotes(e.Flags)...)
	if len(e.Depends) > 0 {
		cd.Notes = append(cd.Notes, "depends on "+strings.Join(e.Depends, ", ")+" (installed automatically; the bucket must be enabled)")
	}
	for _, f := range e.Flags {
		if f == "hooks" && !cfg.Scoop.Hooks {
			cd.Supported = false
			cd.Notes = append(cd.Notes, "refused: scoop.hooks=false (set it to true to allow hook scripts)")
		}
		if (f == "hooks" || f == "msi" || f == "inno") && runtime.GOOS != "windows" {
			cd.Confidence = 40
			cd.Notes = append(cd.Notes, "this package targets Windows; it will not run on "+runtime.GOOS)
		}
	}
	return cd
}

func better(a, b resolve.Candidate) bool {
	if a.Supported != b.Supported {
		return a.Supported
	}
	return a.Confidence > b.Confidence
}

// ownerOf returns the owner (part before the first "/") of "owner/repo".
func ownerOf(fullName string) string {
	if i := strings.Index(fullName, "/"); i > 0 {
		return fullName[:i]
	}
	return fullName
}

func brewGet(ctx context.Context, cfg config.Config, name string, logf refresh.Logf) (source.Package, bool) {
	if !cfg.Brew.Enabled {
		return source.Package{}, false
	}
	return refresh.EnsureBrew(ctx, cfg, logf).Get(name)
}
