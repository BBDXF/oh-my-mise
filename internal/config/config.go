// Package config resolves the portable home layout and user settings.
package config

import (
	"os"
	"path/filepath"
)

// Home is the portable root. Everything (mise binary, data, config, cache,
// mirror caches) lives under it so nothing pollutes the system.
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

// Settings is persisted as Home()/config.toml (loading TBD).
type Settings struct {
	Net NetSettings `toml:"net"`
}

// NetSettings: every China-env helper is opt-in and OFF by default.
type NetSettings struct {
	Mirrors  bool   `toml:"mirrors"`  // rewrite our own downloads to GitHub proxy mirrors
	HostsIP  bool   `toml:"hosts_ip"` // local CONNECT proxy with GitHub IP override
	Upstream string `toml:"upstream"` // user's existing proxy, passed through untouched
}
