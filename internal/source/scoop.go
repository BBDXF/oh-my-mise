package source

import (
	"archive/zip"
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

	"github.com/BBDXF/oh-my-mise/internal/cache"
)

// KnownBuckets matches `scoop bucket known`.
var KnownBuckets = map[string]string{
	"main":         "ScoopInstaller/Main",
	"extras":       "ScoopInstaller/Extras",
	"versions":     "ScoopInstaller/Versions",
	"java":         "ScoopInstaller/Java",
	"nerd-fonts":   "matthewjberger/scoop-nerd-fonts",
	"games":        "ScoopInstaller/Games",
	"nonportable":  "ScoopInstaller/Nonportable",
	"php":          "ScoopInstaller/PHP",
	"nirsoft":      "ScoopInstaller/Nirsoft",
	"sysinternals": "niheaven/scoop-sysinternals",
}

type Bucket struct{ Name, Repo string }

// ScoopEntry is one manifest in the index.
type ScoopEntry struct {
	Name     string `json:"name"`
	Bucket   string `json:"bucket"`
	Repo     string `json:"repo"`
	Rel      string `json:"rel"` // path inside the repo, e.g. bucket/ripgrep.json
	Version  string `json:"version"`
	Desc     string `json:"desc,omitempty"`
	Homepage string `json:"homepage,omitempty"`
	// Flags describe what installing needs: "hooks" (PowerShell scripts), "inno", "msi", "7z" (needs 7-Zip), "nsis-or-sfx".
	Flags []string `json:"flags,omitempty"`
	// Depends are Scoop `depends` (installed automatically by the plugin into the app's own directory).
	Depends []string `json:"depends,omitempty"`
}

// Scoop downloads all configured buckets up front and keeps a name/version index, so search and
// install never wait for a per-bucket download. The mise-scoop plugin reads the same directory
// (OMM_SCOOP_DIR), so both share one cache.
type Scoop struct {
	Buckets []Bucket
	Rewrite func(url string) string // mirror rewrite for our own downloads (may be nil)
	entries []ScoopEntry
}

func NewScoop(names []string, extra map[string]string, rewrite func(string) string) *Scoop {
	s := &Scoop{Rewrite: rewrite}
	seen := map[string]bool{}
	for _, n := range names {
		if r, ok := KnownBuckets[n]; ok && !seen[n] {
			seen[n] = true
			s.Buckets = append(s.Buckets, Bucket{n, r})
		}
	}
	var ex []string
	for n := range extra {
		ex = append(ex, n)
	}
	sort.Strings(ex)
	for _, n := range ex {
		if !seen[n] {
			s.Buckets = append(s.Buckets, Bucket{n, extra[n]})
		}
	}
	return s
}

func (s *Scoop) Name() string      { return "scoop" }
func (s *Scoop) Dir() string       { return cache.Path("scoop") }
func (s *Scoop) indexPath() string { return filepath.Join(s.Dir(), "index.json") }
func (s *Scoop) bucketDir(n string) string {
	return filepath.Join(s.Dir(), "buckets", n)
}

// Update downloads every bucket (concurrently), then rebuilds the index. A bucket that fails to
// download keeps its previous copy; an error is returned only if some bucket has no copy at all.
func (s *Scoop) Update(ctx context.Context) error {
	var wg sync.WaitGroup
	errs := make([]error, len(s.Buckets))
	sem := make(chan struct{}, 4)
	for i, b := range s.Buckets {
		wg.Add(1)
		go func(i int, b Bucket) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			errs[i] = s.fetchBucket(ctx, b)
		}(i, b)
	}
	wg.Wait()
	var msgs []string
	for i, e := range errs {
		if e != nil {
			if _, err := os.Stat(s.bucketDir(s.Buckets[i].Name)); err != nil {
				msgs = append(msgs, fmt.Sprintf("%s: %v", s.Buckets[i].Name, e))
			}
		}
	}
	if err := s.buildIndex(); err != nil {
		return err
	}
	_ = cache.Touch("scoop")
	if len(msgs) > 0 {
		return fmt.Errorf("some buckets could not be downloaded (%s)", strings.Join(msgs, "; "))
	}
	return nil
}

func (s *Scoop) fetchBucket(ctx context.Context, b Bucket) error {
	url := "https://github.com/" + b.Repo + "/archive/HEAD.zip"
	if s.Rewrite != nil {
		url = s.Rewrite(url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}
	if err := os.MkdirAll(filepath.Join(s.Dir(), "buckets"), 0o755); err != nil {
		return err
	}
	tmpZip, err := os.CreateTemp(s.Dir(), "bucket-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(tmpZip.Name())
	if _, err := io.Copy(tmpZip, resp.Body); err != nil {
		tmpZip.Close()
		return err
	}
	tmpZip.Close()
	tmpDir := s.bucketDir(b.Name) + ".new"
	_ = os.RemoveAll(tmpDir)
	if err := unzipStrip(tmpZip.Name(), tmpDir); err != nil {
		_ = os.RemoveAll(tmpDir)
		return fmt.Errorf("bad archive from %s: %w", url, err)
	}
	dst := s.bucketDir(b.Name)
	_ = os.RemoveAll(dst)
	return os.Rename(tmpDir, dst)
}

// unzipStrip extracts a GitHub archive, dropping the single top-level directory.
func unzipStrip(zipPath, dest string) error {
	z, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer z.Close()
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	n := 0
	for _, f := range z.File {
		i := strings.Index(f.Name, "/")
		if i < 0 {
			continue
		}
		rel := f.Name[i+1:]
		if rel == "" {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe path %q", f.Name) // zip-slip guard
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		out.Close()
		rc.Close()
		if err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		return fmt.Errorf("empty archive")
	}
	return nil
}

type manifestLite struct {
	Version     any    `json:"version"`
	Description string `json:"description"`
	Homepage    string `json:"homepage"`
	Depends     any    `json:"depends"`
}

// ScoopDepends returns the dependency names of a manifest (string or array), minus what omm provides itself.
func ScoopDepends(v any) []string {
	var raw []string
	switch d := v.(type) {
	case string:
		raw = []string{d}
	case []any:
		for _, x := range d {
			if s, ok := x.(string); ok {
				raw = append(raw, s)
			}
		}
	}
	var out []string
	for _, n := range raw {
		switch n[strings.LastIndex(n, "/")+1:] {
		case "7zip", "innounp", "dark": // provided by omm
			continue
		}
		out = append(out, n)
	}
	return out
}

// Reindex rebuilds index.json from the bucket directories already on disk (no download).
func (s *Scoop) Reindex() error { return s.buildIndex() }

func (s *Scoop) buildIndex() error {
	var out []ScoopEntry
	for _, b := range s.Buckets {
		root := s.bucketDir(b.Name)
		base := filepath.Join(root, "bucket")
		if _, err := os.Stat(base); err != nil {
			base = root // very old layout: manifests at the repo root
		}
		_ = filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".json") {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			data = []byte(strings.TrimPrefix(string(data), "\ufeff"))
			var m manifestLite
			if json.Unmarshal(data, &m) != nil {
				return nil
			}
			flags := ManifestFlags(data)
			ver, _ := m.Version.(string)
			rel, _ := filepath.Rel(root, p)
			out = append(out, ScoopEntry{
				Name: strings.TrimSuffix(d.Name(), ".json"), Bucket: b.Name, Repo: b.Repo,
				Rel: filepath.ToSlash(rel), Version: ver, Desc: m.Description, Homepage: m.Homepage, Flags: flags, Depends: ScoopDepends(m.Depends),
			})
			return nil
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Bucket < out[j].Bucket
	})
	if err := os.MkdirAll(s.Dir(), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(out)
	if err != nil {
		return err
	}
	tmp := s.indexPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	s.entries = out
	return os.Rename(tmp, s.indexPath())
}

// Entries loads the index (built by Update).
func (s *Scoop) Entries() ([]ScoopEntry, error) {
	if s.entries != nil {
		return s.entries, nil
	}
	b, err := os.ReadFile(s.indexPath())
	if err != nil {
		return nil, fmt.Errorf("scoop index not built (run `omm update`): %w", err)
	}
	var e []ScoopEntry
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, err
	}
	s.entries = e
	return e, nil
}

func scoopPkg(e ScoopEntry) Package {
	return Package{Source: "scoop", Name: e.Name, Version: e.Version, Desc: e.Desc, Homepage: e.Homepage, Raw: e}
}

func (s *Scoop) Get(name string) (Package, bool) {
	es, err := s.Entries()
	if err != nil {
		return Package{}, false
	}
	for _, e := range es {
		if e.Name == name {
			return scoopPkg(e), true
		}
	}
	return Package{}, false
}

// Search ranks exact name > prefix > contains > description.
func (s *Scoop) Search(_ context.Context, q string, limit int) ([]Package, error) {
	es, err := s.Entries()
	if err != nil {
		return nil, err
	}
	return rankPackages(len(es), func(i int) (string, string, Package) {
		return es[i].Name, es[i].Desc, scoopPkg(es[i])
	}, q, limit), nil
}

var sevenZipExt = []string{".7z", ".rar", ".tgz", ".tar", ".gz", ".xz", ".zst", ".bz2", ".lzma", ".001", ".iso", ".img"}

// ManifestFlags inspects a manifest for what installing it requires (see ScoopEntry.Flags).
func ManifestFlags(data []byte) []string {
	var m map[string]any
	if json.Unmarshal(data, &m) != nil {
		return nil
	}
	set := map[string]bool{}
	scan := func(d map[string]any) {
		for _, k := range []string{"pre_install", "post_install"} {
			if d[k] != nil {
				set["hooks"] = true
			}
		}
		if inst, ok := d["installer"].(map[string]any); ok && inst["script"] != nil {
			set["hooks"] = true
		}
		var urls []string
		switch u := d["url"].(type) {
		case string:
			urls = []string{u}
		case []any:
			for _, x := range u {
				if s, ok := x.(string); ok {
					urls = append(urls, s)
				}
			}
		}
		for _, u := range urls {
			base, frag, _ := strings.Cut(u, "#")
			name := strings.ToLower(base[strings.LastIndex(base, "/")+1:])
			if i := strings.Index(name, "?"); i >= 0 {
				name = name[:i]
			}
			if frag != "" {
				name = strings.ToLower(strings.TrimPrefix(frag, "/"))
			}
			for _, e := range sevenZipExt {
				if strings.HasSuffix(name, e) {
					set["7z"] = true
				}
			}
			if strings.HasSuffix(name, ".msi") {
				set["msi"] = true
			}
			if strings.HasSuffix(strings.ToLower(base), ".exe") && strings.HasSuffix(name, ".7z") {
				set["nsis-or-sfx"] = true
			}
		}
	}
	scan(m)
	if a, ok := m["architecture"].(map[string]any); ok {
		for _, v := range a {
			if d, ok := v.(map[string]any); ok {
				scan(d)
			}
		}
	}
	if m["innosetup"] == true {
		set["inno"] = true
	}
	var out []string
	for _, k := range []string{"hooks", "inno", "msi", "7z", "nsis-or-sfx"} {
		if set[k] {
			out = append(out, k)
		}
	}
	return out
}

// FlagNotes turns flags into human-readable install notes.
func FlagNotes(flags []string) []string {
	var n []string
	for _, f := range flags {
		switch f {
		case "hooks":
			n = append(n, "runs PowerShell hook scripts from the bucket (Windows)")
		case "inno":
			n = append(n, "InnoSetup installer (needs innounp, auto-provisioned)")
		case "msi":
			n = append(n, "msi package (unpacked with msiexec, Windows)")
		case "7z":
			n = append(n, "archive handled by the built-in extractor")
		case "nsis-or-sfx":
			n = append(n, "exe installer unpacked as an archive (may need the official 7-Zip, auto-downloaded)")
		}
	}
	return n
}
