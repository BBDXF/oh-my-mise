package resolve

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/source"
)

// BrewResolver maps a Homebrew formula to mise install candidates using only the
// formula's upstream metadata. It never installs through brew.
type BrewResolver struct {
	// Registry maps mise registry short names to their preferred backend spec
	// (from `mise registry`); optional.
	Registry map[string]string
	// ReleaseCheck, if set, reports whether a GitHub repo has a release asset
	// for the current OS/arch. nil => unchecked (lower confidence).
	ReleaseCheck func(ctx context.Context, owner, repo string) (bool, error)
}

var (
	reGitHub = regexp.MustCompile(`^https?://github\.com/([^/]+)/([^/#?]+)`)
	reGitLab = regexp.MustCompile(`^https?://gitlab\.com/([^/]+(?:/[^/]+)*?)/-/`)
	reNPM    = regexp.MustCompile(`^https?://registry\.npmjs\.org/(@[^/]+/[^/]+|[^/@][^/]*)/-/`)
	rePyPI   = regexp.MustCompile(`^https?://files\.pythonhosted\.org/`)
)

func (r *BrewResolver) Resolve(ctx context.Context, p source.Package) ([]Candidate, error) {
	f, ok := p.Raw.(source.Formula)
	if !ok {
		return nil, fmt.Errorf("not a brew package: %s", p.Name)
	}
	var out []Candidate

	// 1. same name in the mise registry
	if spec, ok := r.Registry[f.Name]; ok {
		out = append(out, Candidate{Spec: f.Name, Backend: backendOf(spec), Confidence: 95, Supported: true,
			Notes: []string{"in mise registry (" + spec + ")"}})
	}

	up := f.URLs.Stable.URL
	switch {
	case reGitHub.MatchString(up):
		m := reGitHub.FindStringSubmatch(up)
		owner, repo := m[1], strings.TrimSuffix(m[2], ".git")
		c := Candidate{Spec: "github:" + owner + "/" + repo, Backend: "github", Confidence: 50, Supported: true,
			Notes: []string{"upstream is GitHub; release assets not checked"}}
		if r.ReleaseCheck != nil {
			if has, err := r.ReleaseCheck(ctx, owner, repo); err == nil {
				if has {
					c.Confidence, c.Notes = 80, []string{"latest release has an asset for this OS/arch"}
				} else {
					c.Confidence, c.Supported = 10, false
					c.Notes = []string{"no prebuilt release asset for this OS/arch (source-only?)"}
				}
			}
		}
		out = append(out, c)
	case reNPM.MatchString(up):
		out = append(out, Candidate{Spec: "npm:" + reNPM.FindStringSubmatch(up)[1], Backend: "npm", Confidence: 70, Supported: true,
			Notes: []string{"upstream is an npm package"}})
	case rePyPI.MatchString(up):
		out = append(out, Candidate{Spec: "pipx:" + f.Name, Backend: "pipx", Confidence: 60, Supported: true,
			Notes: []string{"upstream is on PyPI; package name assumed equal to formula name"}})
	case reGitLab.MatchString(up):
		out = append(out, Candidate{Spec: "gitlab:" + reGitLab.FindStringSubmatch(up)[1], Backend: "gitlab", Confidence: 40, Supported: true,
			Notes: []string{"upstream is GitLab; release assets not checked"}})
	}

	// homepage fallback to GitHub when the source URL is a generic tarball host
	if len(out) == 0 {
		if u, err := url.Parse(f.Homepage); err == nil && u.Host == "github.com" {
			if m := reGitHub.FindStringSubmatch(f.Homepage); m != nil {
				out = append(out, Candidate{Spec: "github:" + m[1] + "/" + strings.TrimSuffix(m[2], ".git"),
					Backend: "github", Confidence: 30, Supported: true,
					Notes: []string{"found via homepage; release assets not checked"}})
			}
		}
	}

	if len(out) == 0 && p.Source == "brew-cask" {
		out = append(out, Candidate{Backend: "none", Supported: false,
			Notes:   []string{"macOS GUI app (dmg/pkg/zip from " + hostOf(up) + "); mise cannot install it"},
			Command: "brew install --cask " + f.Name})
	}
	if len(out) == 0 {
		note := "upstream is a source tarball (" + hostOf(up) + "); no prebuilt binary mapping"
		if len(f.Dependencies) > 0 {
			note += fmt.Sprintf("; formula has %d runtime deps", len(f.Dependencies))
		}
		out = append(out, Candidate{Backend: "none", Supported: false, Notes: []string{note, "use the system package manager"}})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Confidence > out[j].Confidence })
	return out, nil
}

func backendOf(spec string) string {
	if i := strings.Index(spec, ":"); i > 0 {
		return spec[:i]
	}
	return "core"
}

func hostOf(u string) string {
	if p, err := url.Parse(u); err == nil && p.Host != "" {
		return p.Host
	}
	return "unknown"
}
