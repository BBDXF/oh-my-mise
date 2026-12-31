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
func Home() string {
	if v := os.Getenv("OMM_HOME"); v != "" {
		return v
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".oh-my-mise")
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
	Mise   Mise   `toml:"mise"`
	Brew   Brew   `toml:"brew"`
	Scoop  Scoop  `toml:"scoop"`
	System System `toml:"system"`
	Net    Net    `toml:"net"`
	Web    Web    `toml:"web"`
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
	// TTL: search/info/install refresh the cached index when older than this (e.g. "24h"); "0" = manual `omm update` only.
	TTL string `toml:"ttl"`
}

type Scoop struct {
	// Buckets enabled by default (known names: main extras versions java nerd-fonts games nonportable php nirsoft sysinternals).
	Buckets []string `toml:"buckets"`
	// ExtraBuckets adds custom buckets: name = "owner/repo".
	ExtraBuckets map[string]string `toml:"extra_buckets"`
	// Hooks runs PowerShell hook scripts of manifests (pre_install/installer/post_install) via the bundled
	// prelude (Windows). false = such packages are refused.
	Hooks bool `toml:"hooks"`
	// RefreshTTL: how long a downloaded bucket is reused before re-downloading (stale copy is used if refresh fails).
	RefreshTTL string `toml:"refresh_ttl"`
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
	ProbeTTL      string   `toml:"probe_ttl"`      // reuse probe results for this long, e.g. "6h"
	HostsIP       bool     `toml:"hosts_ip"`       // local CONNECT proxy that dials known GitHub IPs
	HostsSource   string   `toml:"hosts_source"`   // GitHub520-format hosts.json
	ProxyListen   string   `toml:"proxy_listen"`   // listen address of the local CONNECT proxy
	UpstreamProxy string   `toml:"upstream_proxy"` // your existing proxy; passed through untouched
	// Rewritten URL prefixes written into mise url_replacements.
	Rewrite []string `toml:"rewrite"`
}

// System: search the OS package manager (apt/dnf/pacman/zypper/apk/winget) for discovery only.
// omm never runs system installs (they need root); it prints the command instead.
type System struct {
	Enabled  bool     `toml:"enabled"`
	Managers []string `toml:"managers"` // empty = auto-detect all present
}

type Web struct {
	Listen string `toml:"listen"`
}

func Default() Config {
	return Config{
		Mise: Mise{Repo: "jdx/mise"},
		Brew: Brew{Enabled: runtime.GOOS != "windows", API: "https://formulae.brew.sh/api/formula.json", TTL: "24h"},
		Scoop: Scoop{
			Buckets:    []string{"main", "extras", "versions", "java", "nerd-fonts"},
			Enabled:    runtime.GOOS == "windows",
			RefreshTTL: "24h",
			Hooks:      true,
		},
		Net: Net{
			MirrorSource: "https://raw.githubusercontent.com/mihsian77/MirrorHub/main/data/github/mirrors.json",
			MirrorMax:    3,
			ProbeTimeout: "8s",
			ProbeTTL:     "6h",
			HostsSource:  "https://raw.hellogithub.com/hosts.json",
			ProxyListen:  "127.0.0.1:7789",
			Rewrite: []string{
				"https://github.com/",
				"https://raw.githubusercontent.com/",
				"https://codeload.github.com/",
			},
		},
		System: System{Enabled: true},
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

// BrewTTL returns the brew index refresh interval; 0 means manual only.
func (b Brew) TTLDuration() time.Duration {
	if b.TTL == "0" || b.TTL == "" {
		return 0
	}
	return parseDur(b.TTL, 24*time.Hour)
}

func (n Net) Timeout() time.Duration { return parseDur(n.ProbeTimeout, 8*time.Second) }
func (n Net) TTL() time.Duration     { return parseDur(n.ProbeTTL, 6*time.Hour) }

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
