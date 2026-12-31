package source

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/cache"
)

// AquaVersions caches the latest version of aqua packages. registry.yaml carries no versions, so they are
// looked up lazily (only for packages that show up in search results) and remembered here; entries expire
// with the single cache TTL like everything else (ttl <= 0: never, i.e. refreshed only when missing).
type AquaVersions struct {
	path string
	mu   sync.Mutex
	m    map[string]aquaVer
}

type aquaVer struct {
	V string `json:"v"`
	T int64  `json:"t"`
}

func LoadAquaVersions() *AquaVersions {
	a := &AquaVersions{path: filepath.Join(cache.Path("aqua"), "versions.json"), m: map[string]aquaVer{}}
	if b, err := os.ReadFile(a.path); err == nil {
		_ = json.Unmarshal(b, &a.m)
	}
	return a
}

// Get returns the cached version and whether it is still fresh. A stale value is returned too (fresh=false),
// so it can be shown when the refresh fails.
func (a *AquaVersions) Get(id string, ttl time.Duration) (v string, fresh bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	e, ok := a.m[id]
	if !ok || e.V == "" {
		return "", false
	}
	return e.V, ttl <= 0 || time.Since(time.Unix(e.T, 0)) < ttl
}

func (a *AquaVersions) Put(id, v string) {
	a.mu.Lock()
	a.m[id] = aquaVer{V: v, T: time.Now().Unix()}
	a.mu.Unlock()
}

func (a *AquaVersions) Save() error {
	a.mu.Lock()
	data, _ := json.Marshal(a.m)
	a.mu.Unlock()
	return writeAtomic(a.path, data)
}
