package netx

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
	"sync"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/cache"
	"github.com/BBDXF/oh-my-mise/internal/config"
)

// Mirror is a prefix-style GitHub proxy: {Node}/{original github url}.
type Mirror struct {
	ID        string    `json:"id"`
	URL       string    `json:"url"`
	Source    string    `json:"source"` // "manual" | "list" | "cache" | "seed"
	ListMS    int       `json:"list_ms,omitempty"`
	OK        bool      `json:"ok"`
	Verified  bool      `json:"verified"`   // raw content matched the known file
	LatencyMS int64     `json:"latency_ms"` // measured here, 0 if failed
	ReleaseOK bool      `json:"release_ok"` // Range request on a release asset worked
	Err       string    `json:"err,omitempty"`
	ProbedAt  time.Time `json:"probed_at"`
}

type Result struct {
	Mirrors  []Mirror  `json:"mirrors"`
	ProbedAt time.Time `json:"probed_at"`
}

type listFile struct {
	Nodes []struct {
		ID           string   `json:"id"`
		URL          string   `json:"url"`
		Template     string   `json:"url_template"`
		Capabilities []string `json:"capabilities"`
		LatencyMS    int      `json:"latency_ms"`
	} `json:"nodes"`
}

const (
	probeRaw     = "https://raw.githubusercontent.com/octocat/Hello-World/master/README"
	probeRawBody = "Hello World!"
	probeRelease = "https://github.com/BurntSushi/ripgrep/releases/download/14.1.1/ripgrep-14.1.1-x86_64-unknown-linux-musl.tar.gz"
)

func cachePath() string { return cache.Path("mirrors") }

// Candidates returns the manual mirrors followed by the list's prefix-style release-capable nodes.
func Candidates(ctx context.Context, cfg config.Net) ([]Mirror, error) {
	var out []Mirror
	seen := map[string]bool{}
	add := func(m Mirror) {
		m.URL = strings.TrimRight(m.URL, "/")
		if m.URL != "" && !seen[m.URL] {
			seen[m.URL] = true
			out = append(out, m)
		}
	}
	for _, u := range cfg.MirrorManual {
		add(Mirror{ID: u, URL: u, Source: "manual"})
	}
	if cfg.MirrorSource != "" {
		var lf listFile
		fetched := false
		if _, err := FetchSourceJSON(ctx, cfg, cfg.MirrorSource, &lf); err != nil {
			if len(out) == 0 {
				// Bootstrap: when the remote list is unreachable (e.g. raw.githubusercontent.com is
				// blocked and no proxy/hosts entry worked), fall back to cached healthy mirrors and
				// built-in seed mirrors. They still have to pass the normal health probe.
				for _, u := range cachedMirrorURLs(cfg) {
					add(Mirror{ID: u, URL: u, Source: "cache"})
				}
				for _, u := range seedMirrors {
					add(Mirror{ID: u, URL: u, Source: "seed"})
				}
			}
			if len(out) == 0 {
				return nil, fmt.Errorf("mirror list %s: %w", cfg.MirrorSource, err)
			}
		} else {
			fetched = true
		}
		if fetched {
			for _, n := range lf.Nodes {
				if n.Template != "{node_url}/{github_url}" || !has(n.Capabilities, "release") {
					continue
				}
				add(Mirror{ID: n.ID, URL: n.URL, Source: "list", ListMS: n.LatencyMS})
			}
		}
	}
	return out, nil
}

func has(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func getJSONWith(ctx context.Context, client *http.Client, url string, to time.Duration, v any) error {
	ctx, cancel := context.WithTimeout(ctx, to*2)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// ProbeOne verifies a mirror: raw content must match a known file; then a 1KB Range request on a release asset.
func ProbeOne(ctx context.Context, m Mirror, to time.Duration) Mirror {
	return probeOne(ctx, m, to, DirectHTTPClient())
}

func probeOne(ctx context.Context, m Mirror, to time.Duration, client *http.Client) Mirror {
	m.ProbedAt = time.Now()
	c, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	start := time.Now()
	body, status, err := fetchWith(c, client, m.URL+"/"+probeRaw, "", 4096)
	if err != nil {
		m.Err = err.Error()
		return m
	}
	m.LatencyMS = time.Since(start).Milliseconds()
	if status != 200 {
		m.Err = fmt.Sprintf("raw: HTTP %d", status)
		return m
	}
	if !strings.Contains(string(body), probeRawBody) {
		m.Err = "raw: content mismatch (landing page or tampered)"
		return m
	}
	m.Verified, m.OK = true, true
	c2, cancel2 := context.WithTimeout(ctx, to)
	defer cancel2()
	b2, st2, err := fetchWith(c2, client, m.URL+"/"+probeRelease, "bytes=0-1023", 2048)
	// gzip magic 1f 8b proves we got the real archive, not an HTML error page
	m.ReleaseOK = err == nil && (st2 == 206 || st2 == 200) && len(b2) >= 2 && b2[0] == 0x1f && b2[1] == 0x8b
	return m
}

func fetchWith(ctx context.Context, client *http.Client, url, rng string, max int64) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, max))
	return b, resp.StatusCode, err
}

// Probe probes all candidates concurrently (bounded) and returns them ranked best-first.
func Probe(ctx context.Context, cfg config.Net) (Result, error) {
	cands, err := Candidates(ctx, cfg)
	if err != nil {
		return Result{}, err
	}
	res := make([]Mirror, len(cands))
	client := ProbeClient(cfg)
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, c := range cands {
		wg.Add(1)
		go func(i int, c Mirror) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			res[i] = probeOne(ctx, c, cfg.Timeout(), client)
		}(i, c)
	}
	wg.Wait()
	sort.SliceStable(res, func(i, j int) bool { return less(res[i], res[j]) })
	r := Result{Mirrors: res, ProbedAt: time.Now()}
	_ = SaveResult(r)
	return r, nil
}

// better = manual first (user intent), then release-capable, then faster.
func less(a, b Mirror) bool {
	if a.OK != b.OK {
		return a.OK
	}
	if a.ReleaseOK != b.ReleaseOK {
		return a.ReleaseOK
	}
	if (a.Source == "manual") != (b.Source == "manual") {
		return a.Source == "manual"
	}
	return a.LatencyMS < b.LatencyMS
}

func SaveResult(r Result) error {
	if err := os.MkdirAll(filepath.Dir(cachePath()), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(r, "", " ")
	if err := os.WriteFile(cachePath(), b, 0o644); err != nil {
		return err
	}
	return cache.Touch("mirrors")
}

func LoadResult() (Result, bool) {
	var r Result
	b, err := os.ReadFile(cachePath())
	if err != nil || json.Unmarshal(b, &r) != nil {
		return r, false
	}
	return r, true
}

// Best returns cached results unless stale (older than ttl) or force, in which case it re-probes.
func Best(ctx context.Context, cfg config.Net, ttl time.Duration, force bool) (Result, error) {
	if !force && !cache.Stale("mirrors", ttl) {
		if r, ok := LoadResult(); ok {
			return r, nil
		}
	}
	return Probe(ctx, cfg)
}

// Usable returns up to cfg.MirrorMax healthy release-capable mirrors.
func Usable(r Result, max int) []Mirror {
	var out []Mirror
	for _, m := range r.Mirrors {
		if m.OK && m.ReleaseOK {
			out = append(out, m)
			if max > 0 && len(out) >= max {
				break
			}
		}
	}
	return out
}

// Rewrite maps a URL through the best mirror if it matches a configured prefix (for our own downloads).
func Rewrite(cfg config.Net, best []Mirror, raw string) string {
	if len(best) == 0 {
		return raw
	}
	for _, p := range cfg.Rewrite {
		if strings.HasPrefix(raw, p) {
			return best[0].URL + "/" + raw
		}
	}
	return raw
}

// MiseConfFile is the file omm owns inside mise's conf.d (mise merges it with user config).
func MiseConfFile() string { return filepath.Join(config.MiseConf(), "conf.d", "oh-my-mise.toml") }

// RenderMise renders `[settings.url_replacements]`.
//
// With hosts_ip enabled, GitHub URLs are routed through the local gateway so every request uses
// the fixed chain upstream proxy > hosts IP > GitHub mirrors, with per-request failover. Without
// hosts_ip, mirrors (if enabled) are applied directly as before.
func RenderMise(cfg config.Net, best []Mirror) string {
	var b strings.Builder
	b.WriteString("# Managed by oh-my-mise (`omm net`). Do not edit; changes are overwritten.\n")
	b.WriteString("# " + Attribution + "\n")
	hasRules := cfg.HostsIP || len(best) > 0
	if !hasRules {
		return b.String()
	}
	b.WriteString("[settings.url_replacements]\n")
	if cfg.HostsIP {
		base := GatewayBase(cfg)
		for _, p := range cfg.Rewrite {
			fmt.Fprintf(&b, "%q = %q\n", p, base+p)
		}
		return b.String()
	}
	for _, p := range cfg.Rewrite {
		fmt.Fprintf(&b, "%q = %q\n", p, best[0].URL+"/"+p)
	}
	return b.String()
}

// ApplyMise writes (enabled) or removes (disabled) the managed conf.d file.
func ApplyMise(cfg config.Net, best []Mirror) error {
	p := MiseConfFile()
	enabled := cfg.HostsIP || (cfg.Mirrors && len(best) > 0)
	if !enabled {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(RenderMise(cfg, best)), 0o644)
}
