// Package githubrepo queries GitHub's official repository search API as a last-resort
// discovery source. When every other index misses a name (for example a GUI app like
// Freelens that ships only as release binaries and is in no package registry), `omm search`
// and `omm install` fall back to api.github.com/search/repositories so the user can still
// find it and install it through mise's github backend.
//
// Requests go through the same fallback chain as everything else (upstream proxy > hosts IP
// > mirrors > direct), send GITHUB_TOKEN when it is set, and never forward that token to
// third-party mirrors (netx strips Authorization on mirror routes).
package githubrepo

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/netx"
)

// BaseURL is GitHub's repository search endpoint. Tests replace it with an httptest server.
var BaseURL = "https://api.github.com"

// Repo is one GitHub repository as returned by the search API.
type Repo struct {
	FullName    string `json:"full_name"`
	Description string `json:"description"`
	Stars       int    `json:"stargazers_count"`
	Archived    bool   `json:"archived"`
	HTMLURL     string `json:"html_url"`
}

// Name returns the repository name (the part after the last "/").
func (r Repo) Name() string {
	if i := strings.LastIndex(r.FullName, "/"); i >= 0 {
		return r.FullName[i+1:]
	}
	return r.FullName
}

// ShouldSearch reports whether GitHub's repository search should run as a regular source:
// always when force is set or threshold <= 0 (0 = always search), otherwise only when the query
// returned fewer than threshold results from the other sources.
func ShouldSearch(local, threshold int, force bool) bool {
	if force {
		return true
	}
	if threshold <= 0 {
		return true
	}
	return local < threshold
}

// Search runs one GitHub repository search and returns the top repos by stars.
// The query reuses the GitHub search syntax, e.g. "freelens" or "name in:name".
func Search(ctx context.Context, cfg config.Net, query string, limit int) ([]Repo, error) {
	if limit <= 0 {
		limit = 5
	}
	u := BaseURL + "/search/repositories?q=" + url.QueryEscape(query) +
		"&sort=stars&order=desc&per_page=" + strconv.Itoa(limit)
	header := http.Header{}
	if t := os.Getenv("GITHUB_TOKEN"); t != "" {
		header.Set("Authorization", "Bearer "+t)
	}
	var resp struct {
		TotalCount int    `json:"total_count"`
		Items      []Repo `json:"items"`
	}
	if _, err := netx.FetchSourceJSONOpts(ctx, cfg, u,
		netx.SourceOptions{Header: header, VerifyMirror: cfg.VerifyMetadata}, &resp); err != nil {
		if strings.Contains(err.Error(), "HTTP 403") || strings.Contains(err.Error(), "rate limit") {
			return nil, fmt.Errorf("GitHub repository search: %w (rate-limited; set GITHUB_TOKEN and retry)", err)
		}
		return nil, fmt.Errorf("GitHub repository search: %w", err)
	}
	return resp.Items, nil
}
