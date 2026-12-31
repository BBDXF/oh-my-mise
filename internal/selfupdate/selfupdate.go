// Package selfupdate replaces the omm executable(s) with the latest GitHub release: it picks the archive for
// this OS/arch, verifies it against the digest from the release API and the release's SHA256SUMS (mirrors are
// untrusted transports), unpacks it and swaps the binaries next to the running one. omm-data/ and any config
// are never touched.
package selfupdate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/archive"
	"github.com/BBDXF/oh-my-mise/internal/verify"
)

const DefaultRepo = "BBDXF/oh-my-mise"

type Options struct {
	Repo    string // owner/repo
	API     string // override for tests: full URL of the "latest release" JSON
	Current string // running version, e.g. "v0.1.1" ("dev..." = unreleased build)
	Exe     string // executable to replace (default: os.Executable)
	Rewrite func(string) string
	Logf    func(string, ...any)
	Force   bool // allow replacing a dev build / reinstalling the same version
}

func (o Options) logf(f string, a ...any) {
	if o.Logf != nil {
		o.Logf(f, a...)
	}
}

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

// AssetName is the release archive for a platform.
func AssetName(tag, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("omm-%s-%s-%s%s", tag, goos, goarch, ext)
}

// Newer reports whether tag is a higher version than current. Non-release builds ("dev...") are never "newer"
// than anything: they report false so callers can decide (Force).
func Newer(tag, current string) bool {
	a, ok1 := parse(tag)
	b, ok2 := parse(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) < 1 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func fetchRelease(ctx context.Context, o Options) (release, error) {
	var rel release
	api := o.API
	if api == "" {
		repo := o.Repo
		if repo == "" {
			repo = DefaultRepo
		}
		api = "https://api.github.com/repos/" + repo + "/releases/latest"
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, api, nil)
	if t := os.Getenv("GITHUB_TOKEN"); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return rel, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return rel, fmt.Errorf("release lookup: HTTP %d from %s", resp.StatusCode, api)
	}
	return rel, json.NewDecoder(resp.Body).Decode(&rel)
}

// Check returns the latest release tag and whether it is newer than the running version.
func Check(ctx context.Context, o Options) (tag string, newer bool, err error) {
	rel, err := fetchRelease(ctx, o)
	if err != nil {
		return "", false, err
	}
	return rel.Tag, Newer(rel.Tag, o.Current), nil
}

func get(ctx context.Context, url string, w io.Writer) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download %s: HTTP %d", url, resp.StatusCode)
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

// Apply updates to the latest release. It returns the installed tag.
func Apply(ctx context.Context, o Options) (string, error) {
	rel, err := fetchRelease(ctx, o)
	if err != nil {
		return "", err
	}
	if !o.Force {
		if _, ok := parse(o.Current); !ok {
			return "", fmt.Errorf("this is a development build (%s); use --force to replace it with %s", o.Current, rel.Tag)
		}
		if !Newer(rel.Tag, o.Current) {
			return rel.Tag, fmt.Errorf("already up to date (%s)", o.Current)
		}
	}
	name := AssetName(rel.Tag, runtime.GOOS, runtime.GOARCH)
	var url, digest, sumsURL string
	for _, a := range rel.Assets {
		switch a.Name {
		case name:
			url, digest = a.URL, verify.Digest(a.Digest)
		case "SHA256SUMS":
			sumsURL = a.URL
		}
	}
	if url == "" {
		return "", fmt.Errorf("release %s has no asset %s", rel.Tag, name)
	}
	want := digest
	if sumsURL != "" { // fetched directly, never through a mirror
		var b strings.Builder
		if get(ctx, sumsURL, &b) == nil {
			if h := verify.ParseSums(b.String())[name]; h != "" {
				if want != "" && !strings.EqualFold(want, h) {
					return "", fmt.Errorf("release digest and SHA256SUMS disagree for %s", name)
				}
				want = h
			}
		}
	}
	if want == "" {
		return "", fmt.Errorf("no checksum published for %s; refusing to install an unverified binary", name)
	}
	work, err := os.MkdirTemp("", "omm-update-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	pkg := filepath.Join(work, name)
	dl := url
	if o.Rewrite != nil {
		dl = o.Rewrite(url)
	}
	o.logf("downloading %s", dl)
	f, err := os.Create(pkg)
	if err != nil {
		return "", err
	}
	if err := get(ctx, dl, f); err != nil {
		f.Close()
		return "", err
	}
	f.Close()
	if err := verify.CheckFile(pkg, want); err != nil {
		return "", fmt.Errorf("update rejected: %w", err)
	}
	out := filepath.Join(work, "x")
	if err := archive.Extract(pkg, out, ""); err != nil {
		return "", err
	}
	exe := o.Exe
	if exe == "" {
		if exe, err = os.Executable(); err != nil {
			return "", err
		}
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
	}
	dir := filepath.Dir(exe)
	top := filepath.Join(out, strings.TrimSuffix(strings.TrimSuffix(name, ".tar.gz"), ".zip"))
	if _, err := os.Stat(top); err != nil {
		top = out
	}
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	replaced := 0
	for _, bin := range []string{"omm" + ext, "omm-gui" + ext} {
		src := filepath.Join(top, bin)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		dst := filepath.Join(dir, bin)
		if bin != filepath.Base(exe) { // companions are replaced only if they were installed
			if _, err := os.Stat(dst); err != nil {
				continue
			}
		}
		if err := swap(src, dst); err != nil {
			return "", fmt.Errorf("replace %s: %w", dst, err)
		}
		replaced++
	}
	if replaced == 0 {
		return "", fmt.Errorf("the archive contains no omm executable")
	}
	return rel.Tag, nil
}

// swap installs src over dst. The running executable cannot be overwritten on Windows but can be renamed, so the
// old file is moved aside first (best-effort cleanup; a leftover .old is harmless).
func swap(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	tmp := dst + ".new"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return err
	}
	old := dst + ".old"
	_ = os.Remove(old)
	if _, err := os.Stat(dst); err == nil {
		if err := os.Rename(dst, old); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Rename(old, dst) // roll back
		return err
	}
	_ = os.Remove(old)
	return nil
}
