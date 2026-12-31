// Package source defines package catalogs that can be searched. A Source only
// answers "what exists"; turning a hit into an installable mise spec is the
// job of package resolve.
package source

import "context"

// Package is a catalog entry (normalized across sources).
type Package struct {
	Source   string // "mise" | "aqua" | "scoop" | "brew"
	Name     string
	Version  string
	Desc     string
	Homepage string
	Upstream string // canonical upstream url if known (github/gitlab/npm/pypi...)
	Raw      any    // source-specific payload for the resolver
}

type Source interface {
	Name() string
	// Update refreshes the local index cache (download formula.json, git pull buckets...).
	Update(ctx context.Context) error
	Search(ctx context.Context, query string, limit int) ([]Package, error)
}
