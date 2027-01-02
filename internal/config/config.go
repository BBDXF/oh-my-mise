// Package config is the single entry point for all oh-my-mise options.
// The file is Home()/config.toml (override path with OMM_CONFIG). Every key has a default,
// so the file may be absent or partial. Environment variables OMM_* still win where noted.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	toml "github.com/pelletier/go-toml/v2"
)

// Home is the portable root. Everything (mise binary, data, config, cache) lives under it.
// Override with OMM_HOME.
// Precedence: $OMM_HOME, then an "omm-data" directory next to the executable (portable mode), then ~/.oh-my-mise.
func Home() string {
	if v := os.Getenv("OMM_HOME"); v != "" {
		return v
	}
	if p := portableDir(); p != "" {
		return p
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".oh-my-mise")
}

// portableDir returns <exe dir>/omm-data when it exists.
func portableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	d := filepath.Join(filepath.Dir(exe), "omm-data")
	if st, err := os.Stat(d); err == nil && st.IsDir() {
		return d
	}
	return ""
}

func Bin() string       { return filepath.Join(Home(), "bin") }
func MiseData() string  { return filepath.Join(Home(), "mise", "data") }
func MiseConf() string  { return filepath.Join(Home(), "mise", "config") }
func MiseCache() string { return filepath.Join(Home(), "mise", "cache") }
func Cache() string     { return filepath.Join(Home(), "cache") }

// Path of the config file.
func Path() string {
	if v := os.Getenv("OMM_CONFIG"); v != "" {
		return v
	}
	return filepath.Join(Home(), "config.toml")
}

type Config struct {
	Mise   Mise          `toml:"mise"`
	Brew   Brew          `toml:"brew"`
	Aqua   Aqua          `toml:"aqua"`
	Conda  Conda         `toml:"conda"`
	Scoop  Scoop         `toml:"scoop"`
	System System        `toml:"system"`
	Net    Net           `toml:"net"`
	Search SearchConfig  `toml:"search"`
	Cache  CacheSettings `toml:"cache"`
	Tools  Tools         `toml:"tools"`
	Web    Web           `toml:"web"`
}

// SearchConfig controls omm's own cross-source search.
type SearchConfig struct {
	// GithubMinResults treats GitHub's repository search as a regular source, gated by a
	// threshold on how many local results a query returned: it runs only when the query has
	// fewer than this many results from the other sources. 0 = always include GitHub search.
	GithubMinResults int `toml:"github_min_results"`
}

type Mise struct {
	Bin string `toml:"bin"` // explicit mise binary; empty => portable $OMM_HOME/bin, then PATH
	// Env is extra environment passed to every mise invocation.
	Env map[string]string `toml:"env"`
	// Repo used to download the portable mise ("owner/repo"), and optional pinned version ("" = latest).
	Repo    string `toml:"repo"`
	Version string `toml:"version"`
}

type Brew struct {
	// Enabled uses the Homebrew formula index for discovery (default: Linux/macOS; off on Windows where Scoop is the native source).
	Enabled bool   `toml:"enabled"`
	API     string `toml:"api"` // formula.json URL (official or a mirror)
	// Casks also indexes Homebrew casks (macOS GUI apps) for discovery; default on for macOS only.
	Casks bool `toml:"casks"`
}

// Aqua: the aqua-registry index (discovery of tools mise's own registry has no short name for; installed with
// mise's `aqua:` backend).
type Aqua struct {
	Enabled     bool   `toml:"enabled"`
	RegistryURL string `toml:"registry_url"`
	// Versions looks up the latest version of the aqua packages in search results (via `mise latest`, cached
	// with the cache TTL, a few seconds at most). The registry itself has no versions.
	Versions bool `toml:"versions"`
}

// Conda: conda-forge package index (needs mise's `conda:` backend). Off by default: a 24 MB download.
type Conda struct {
	Enabled    bool   `toml:"enabled"`
	ChannelURL string `toml:"channel_url"` // official or a mirror, e.g. https://mirrors.tuna.tsinghua.edu.cn/anaconda/cloud/conda-forge
}

type Scoop struct {
	// Buckets enabled by default (known names: main extras versions java nerd-fonts games nonportable php nirsoft sysinternals).
	Buckets []string `toml:"buckets"`
	// ExtraBuckets adds custom buckets: name = "owner/repo".
	ExtraBuckets map[string]string `toml:"extra_buckets"`
	// Hooks runs PowerShell hook scripts of manifests (pre_install/installer/post_install) via the bundled
	// prelude (Windows). false = such packages are refused.
	Hooks bool `toml:"hooks"`
	// Enabled installs/links the embedded mise-scoop plugin in `omm setup` (default: Windows only).
	Enabled bool `toml:"enabled"`
}

// Net: every China-environment helper is opt-in (all off by default).
type Net struct {
	Mirrors       bool     `toml:"mirrors"`        // write mise url_replacements for GitHub via a healthy mirror
	MirrorSource  string   `toml:"mirror_source"`  // machine-readable mirror list (MirrorHub format)
	MirrorManual  []string `toml:"mirror_manual"`  // extra mirror prefixes, tried first (e.g. https://gh-proxy.com)
	MirrorMax     int      `toml:"mirror_max"`     // how many mirrors to keep (failover order)
	ProbeTimeout  string   `toml:"probe_timeout"`  // per-probe timeout, e.g. "8s"
	HostsIP       bool     `toml:"hosts_ip"`       // local CONNECT proxy that dials known GitHub IPs
	HostsSource   string   `toml:"hosts_source"`   // GitHub520-format hosts.json
	ProxyListen   string   `toml:"proxy_listen"`   // listen address of the local CONNECT proxy
	UpstreamProxy string   `toml:"upstream_proxy"` // your existing proxy; passed through untouched
	// VerifyMetadata requires two distinct mirrors to return identical GitHub release metadata
	// when setup fetches it through a mirror (off by default: slower, but tamper-resistant).
	VerifyMetadata bool `toml:"verify_metadata"`
	// VerifyChecksums verifies the downloaded mise archive against the release SHA256
	// (off by default; enable for stricter supply-chain checking).
	VerifyChecksums bool `toml:"verify_checksums"`
	// Rewritten URL prefixes written into mise url_replacements.
	Rewrite []string `toml:"rewrite"`
}

// System: search the OS package manager (apt/dnf/pacman/zypper/apk/winget) for discovery only.
// omm never runs system installs (they need root); it prints the command instead.
type System struct {
	Enabled  bool     `toml:"enabled"`
	Managers []string `toml:"managers"` // empty = auto-detect all present
}

// Cache: one TTL for everything omm caches under $OMM_HOME/cache (see `omm cache status`).
type CacheSettings struct {
	TTL string `toml:"ttl"` // e.g. "24h"; "0" = refresh only via `omm update` / `omm cache refresh`
}

// Tools: helper programs omm downloads itself (never via Scoop).
type Tools struct {
	// SevenZip: download the official 7-Zip at setup (fallback extractor for NSIS/cab/iso... that the
	// built-in Go extractor cannot read). false = download lazily, only when such an archive appears.
	Prefetch bool `toml:"prefetch"`
	// SevenZipURL overrides the download URL of the platform asset (e.g. a third-party/internal mirror).
	SevenZipURL string `toml:"sevenzip_url"`
}

type Web struct {
	Listen string `toml:"listen"`
}

func Default() Config {
	return Config{
		Mise:  Mise{Repo: "jdx/mise"},
		Brew:  Brew{Enabled: runtime.GOOS != "windows", API: "https://formulae.brew.sh/api/formula.json", Casks: runtime.GOOS == "darwin"},
		Aqua:  Aqua{Enabled: true, Versions: true, RegistryURL: "https://raw.githubusercontent.com/aquaproj/aqua-registry/main/registry.yaml"},
		Conda: Conda{ChannelURL: "https://conda.anaconda.org/conda-forge"},
		Scoop: Scoop{
			Buckets: []string{"main", "extras", "versions", "java", "nerd-fonts"},
			Enabled: runtime.GOOS == "windows",
			Hooks:   true,
		},
		Net: Net{
			MirrorSource: "https://raw.githubusercontent.com/mihsian77/MirrorHub/main/data/github/mirrors.json",
			MirrorMax:    3,
			ProbeTimeout: "8s",
			HostsSource:  "https://raw.hellogithub.com/hosts.json",
			ProxyListen:  "127.0.0.1:7789",
			Rewrite: []string{
				"https://github.com/",
				"https://raw.githubusercontent.com/",
				"https://codeload.github.com/",
			},
		},
		System: System{Enabled: true},
		Search: SearchConfig{GithubMinResults: 10},
		Cache:  CacheSettings{TTL: "24h"},
		Tools:  Tools{Prefetch: true},
		Web:    Web{Listen: "127.0.0.1:7788"},
	}
}

// Load reads the config file over the defaults. A missing file is fine.
func Load() (Config, error) {
	c := Default()
	data, err := os.ReadFile(Path())
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := toml.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("%s: %w", Path(), err)
	}
	return c, nil
}

// MustLoad returns defaults on error (commands report the error separately via Load when it matters).
func MustLoad() Config {
	c, _ := Load()
	return c
}

func (c Config) Save() error {
	if err := os.MkdirAll(filepath.Dir(Path()), 0o755); err != nil {
		return err
	}
	b, err := toml.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(Path(), b, 0o644)
}

// CacheTTL is the single refresh interval for every cache (brew index, scoop buckets and index,
// mirror ranking, hosts, scoop version history). 0 means "only refresh when asked".
func (c Config) CacheTTL() time.Duration {
	if c.Cache.TTL == "0" {
		return 0
	}
	return parseDur(c.Cache.TTL, 24*time.Hour)
}

func (n Net) Timeout() time.Duration { return parseDur(n.ProbeTimeout, 8*time.Second) }

func parseDur(s string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(s); err == nil && d > 0 {
		return d
	}
	return def
}

// Get returns a value by dotted key ("net.mirrors") as TOML text.
func Get(c Config, key string) (string, error) {
	m, err := toMap(c)
	if err != nil {
		return "", err
	}
	v, ok := lookup(m, strings.Split(key, "."))
	if !ok {
		return "", fmt.Errorf("unknown key %q", key)
	}
	b, err := toml.Marshal(map[string]any{"v": v})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.TrimPrefix(string(b), "v = ")), nil
}

// Set parses value as a TOML value (true, 3, "x", ["a","b"]); bare words are treated as strings.
func Set(c Config, key, value string) (Config, error) {
	var parsed map[string]any
	if err := toml.Unmarshal([]byte("v = "+value), &parsed); err != nil {
		if err2 := toml.Unmarshal([]byte("v = "+quote(value)), &parsed); err2 != nil {
			return c, err
		}
	}
	m, err := toMap(c)
	if err != nil {
		return c, err
	}
	parts := strings.Split(key, ".")
	if _, ok := lookup(m, parts); !ok {
		return c, fmt.Errorf("unknown key %q (see `omm config show`)", key)
	}
	cur := m
	for _, p := range parts[:len(parts)-1] {
		cur = cur[p].(map[string]any)
	}
	cur[parts[len(parts)-1]] = parsed["v"]
	b, err := toml.Marshal(m)
	if err != nil {
		return c, err
	}
	out := Default()
	if err := toml.Unmarshal(b, &out); err != nil {
		return c, fmt.Errorf("invalid value for %s: %w", key, err)
	}
	return out, nil
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"` }

func toMap(c Config) (map[string]any, error) {
	b, err := toml.Marshal(c)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	return m, toml.Unmarshal(b, &m)
}

func lookup(m map[string]any, parts []string) (any, bool) {
	var cur any = m
	for _, p := range parts {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = mm[p]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}
