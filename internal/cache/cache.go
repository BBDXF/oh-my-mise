// Package cache is the single place that knows what omm caches, where, and how old it is.
// Every cached item has a name (brew, scoop, mirrors, hosts); freshness is tracked in
// $OMM_HOME/cache/meta.json and judged against one TTL from config ([cache] ttl).
package cache

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/config"
)

// Known cache items and their location (relative to config.Cache()).
var items = map[string]string{
	"brew":    "brew",         // formula.json
	"aqua":    "aqua",         // index.json (compact aqua-registry)
	"conda":   "conda",        // index.json (compact conda-forge channeldata)
	"scoop":   "scoop",        // buckets/, index.json, history/
	"mirrors": "mirrors.json", // probe ranking
	"hosts":   "hosts.json",   // GitHub IPs
	"tools":   "tools",        // downloaded helper tools (7-Zip); versioned, not TTL-refreshed
}

func Names() []string {
	var n []string
	for k := range items {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

func Path(name string) string { return filepath.Join(config.Cache(), items[name]) }

var mu sync.Mutex

func metaPath() string { return filepath.Join(config.Cache(), "meta.json") }

func readMeta() map[string]time.Time {
	m := map[string]time.Time{}
	if b, err := os.ReadFile(metaPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// Touch records that the item was just refreshed.
func Touch(name string) error {
	mu.Lock()
	defer mu.Unlock()
	m := readMeta()
	m[name] = time.Now()
	if err := os.MkdirAll(config.Cache(), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(m, "", " ")
	return os.WriteFile(metaPath(), b, 0o644)
}

// Updated returns when the item was last refreshed.
func Updated(name string) (time.Time, bool) {
	mu.Lock()
	defer mu.Unlock()
	t, ok := readMeta()[name]
	return t, ok
}

// Stale reports whether the item is missing or older than ttl (ttl <= 0: only if missing).
func Stale(name string, ttl time.Duration) bool {
	if _, err := os.Stat(Path(name)); err != nil {
		return true
	}
	t, ok := Updated(name)
	if !ok {
		return true
	}
	return ttl > 0 && time.Since(t) > ttl
}

type Entry struct {
	Name    string
	Path    string
	Updated time.Time
	Present bool
	Size    int64
}

// Status lists every known cache item.
func Status() []Entry {
	var out []Entry
	for _, n := range Names() {
		e := Entry{Name: n, Path: Path(n)}
		if _, err := os.Stat(e.Path); err == nil {
			e.Present = true
			e.Size = size(e.Path)
		}
		e.Updated, _ = Updated(n)
		out = append(out, e)
	}
	return out
}

func size(p string) int64 {
	var n int64
	_ = filepath.Walk(p, func(_ string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			n += fi.Size()
		}
		return nil
	})
	return n
}

// Clean removes the named items (all if none given) and their freshness records.
func Clean(names ...string) error {
	if len(names) == 0 {
		names = Names()
	}
	mu.Lock()
	defer mu.Unlock()
	m := readMeta()
	for _, n := range names {
		if _, ok := items[n]; !ok {
			continue
		}
		if err := os.RemoveAll(Path(n)); err != nil {
			return err
		}
		delete(m, n)
	}
	b, _ := json.MarshalIndent(m, "", " ")
	_ = os.MkdirAll(config.Cache(), 0o755)
	return os.WriteFile(metaPath(), b, 0o644)
}
