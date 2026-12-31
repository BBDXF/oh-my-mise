// Package sevenzip downloads the official 7-Zip release for this OS/arch (from github.com/ip7z/7zip, with
// www.7-zip.org as a second source, or a user-provided mirror URL), verifies it, and unpacks a ready-to-use
// 7-Zip into the cache. It is used as the fallback extractor for formats the built-in Go extractor cannot
// read (NSIS installers, cab, iso, wim, ...). Scoop is not involved.
package sevenzip

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/archive"
	"github.com/BBDXF/oh-my-mise/internal/cache"
)

const (
	fallbackVersion = "26.07"
	releaseAPI      = "https://api.github.com/repos/ip7z/7zip/releases/latest"
	releaseDL       = "https://github.com/ip7z/7zip/releases/download/%s/%s"
	officialDL      = "https://www.7-zip.org/a/%s"
)

// pinned sha256 for the fallback version (used when the release API is unreachable)
var pinned = map[string]string{
	"7z2607-x64.msi": "0b3eed0aafd44d1a22052d84f487ab563fc05ba46260c3181436f2b9f4c3b82b",
}

type Options struct {
	URL     string              // explicit download URL (a third-party mirror of the platform asset); skips discovery
	Rewrite func(string) string // maps GitHub URLs through the optional mirror (may be nil)
	Logf    func(string, ...any)
	API     string // override releaseAPI (tests)
}

func (o Options) logf(f string, a ...any) {
	if o.Logf != nil {
		o.Logf(f, a...)
	}
}

// AssetName is the official asset for this platform: Windows => the .msi (unpacked with the OS's own msiexec),
// Linux/macOS => the console tarball. version is like "26.07".
func AssetName(goos, goarch, version string) (string, error) {
	v := strings.ReplaceAll(version, ".", "")
	switch goos {
	case "windows":
		if goarch == "arm64" { // no arm64 msi: the x64 build runs under emulation
			goarch = "amd64"
		}
		if goarch == "amd64" {
			return "7z" + v + "-x64.msi", nil
		}
		return "7z" + v + ".msi", nil // 32-bit x86
	case "linux":
		switch goarch {
		case "amd64":
			return "7z" + v + "-linux-x64.tar.xz", nil
		case "arm64":
			return "7z" + v + "-linux-arm64.tar.xz", nil
		}
	case "darwin":
		return "7z" + v + "-mac.tar.xz", nil
	}
	return "", fmt.Errorf("no official 7-Zip build for %s/%s", goos, goarch)
}

func exeNames() []string {
	if runtime.GOOS == "windows" {
		return []string{"7z.exe"}
	}
	return []string{"7zz", "7zzs"}
}

func dir() string { return filepath.Join(cache.Path("tools"), "7zip") }

// Find returns an already-provisioned 7-Zip (our download, else one on PATH).
func Find() (string, bool) {
	for _, n := range exeNames() {
		p := filepath.Join(dir(), n)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, true
		}
	}
	for _, n := range []string{"7zz", "7z", "7za"} {
		if p, err := exec.LookPath(n); err == nil {
			return p, true
		}
	}
	return "", false
}

// Ensure returns a usable 7-Zip, downloading the official release the first time.
func Ensure(ctx context.Context, o Options) (string, error) {
	if p, ok := Find(); ok {
		return p, nil
	}
	return Install(ctx, o)
}

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name   string `json:"name"`
		Digest string `json:"digest"` // "sha256:..."
	} `json:"assets"`
}

// Install always downloads and unpacks 7-Zip into the cache (replacing any previous download).
func Install(ctx context.Context, o Options) (string, error) {
	version, digests := discover(ctx, o)
	asset, err := AssetName(runtime.GOOS, runtime.GOARCH, version)
	if err != nil {
		return "", err
	}
	want := digests[asset]
	if want == "" {
		want = pinned[asset]
	}
	var urls []string
	if o.URL != "" {
		urls = []string{o.URL}
	} else {
		gh := fmt.Sprintf(releaseDL, version, asset)
		if o.Rewrite != nil {
			urls = append(urls, o.Rewrite(gh))
		}
		urls = append(urls, gh, fmt.Sprintf(officialDL, asset))
	}
	tmp, err := os.MkdirTemp("", "omm-7z-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	pkg := filepath.Join(tmp, asset)
	var lastErr error
	for _, u := range urls {
		o.logf("downloading 7-Zip %s", u)
		if lastErr = download(ctx, u, pkg, want); lastErr == nil {
			break
		}
		o.logf("  failed: %v", lastErr)
	}
	if lastErr != nil {
		return "", fmt.Errorf("could not download 7-Zip: %w", lastErr)
	}
	if want == "" {
		o.logf("note: no checksum available for %s; not verified", asset)
	}
	if err := os.RemoveAll(dir()); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir(), 0o755); err != nil {
		return "", err
	}
	if strings.HasSuffix(asset, ".msi") {
		err = unpackMSI(pkg, tmp, dir())
	} else {
		err = unpackTarball(pkg, dir())
	}
	if err != nil {
		return "", err
	}
	p, ok := Find()
	if !ok || !strings.HasPrefix(p, dir()) {
		return "", fmt.Errorf("7-Zip unpacked but the executable was not found in %s", dir())
	}
	_ = cache.Touch("tools")
	return p, nil
}

// discover finds the latest version and per-asset sha256 digests via the release API; falls back to
// the pinned version when the API is unreachable.
func discover(ctx context.Context, o Options) (string, map[string]string) {
	digests := map[string]string{}
	if o.URL != "" {
		// custom URL: infer the version from the file name (7z2607-... => 26.07); else the fallback
		if m := regexpVer(o.URL); m != "" {
			return m, digests
		}
		return fallbackVersion, digests
	}
	api := o.API
	if api == "" {
		api = releaseAPI
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, api, nil)
	if t := os.Getenv("GITHUB_TOKEN"); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fallbackVersion, digests
	}
	defer resp.Body.Close()
	var rel release
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&rel) != nil || rel.Tag == "" {
		return fallbackVersion, digests
	}
	for _, a := range rel.Assets {
		if h := strings.TrimPrefix(a.Digest, "sha256:"); h != a.Digest {
			digests[a.Name] = h
		}
	}
	return rel.Tag, digests
}

func regexpVer(u string) string {
	i := strings.LastIndex(u, "7z")
	if i < 0 || len(u) < i+6 {
		return ""
	}
	d := u[i+2 : i+6]
	for _, c := range d {
		if c < '0' || c > '9' {
			return ""
		}
	}
	return d[:2] + "." + d[2:]
}

func download(ctx context.Context, url, dest, wantSHA string) error {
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
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), resp.Body); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); wantSHA != "" && !strings.EqualFold(got, wantSHA) {
		return fmt.Errorf("sha256 mismatch: got %s want %s", got, wantSHA)
	}
	return nil
}

// unpackTarball: the Linux/macOS console builds are tar.xz archives holding 7zz (and 7zzs).
func unpackTarball(pkg, dest string) error {
	if err := archive.Extract(pkg, dest, ""); err != nil {
		return err
	}
	for _, n := range []string{"7zz", "7zzs"} {
		_ = os.Chmod(filepath.Join(dest, n), 0o755)
	}
	return nil
}

// unpackMSI: administrative install via msiexec (built into Windows), then keep 7z.exe, 7z.dll and the license.
func unpackMSI(msi, work, dest string) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("unpacking an msi needs Windows (msiexec)")
	}
	target := filepath.Join(work, "msi")
	out, err := exec.Command("msiexec", "/a", msi, "/qn", "TARGETDIR="+target).CombinedOutput()
	if err != nil {
		return fmt.Errorf("msiexec: %v: %s", err, strings.TrimSpace(string(out)))
	}
	var src string
	_ = filepath.WalkDir(target, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.EqualFold(d.Name(), "7z.exe") {
			src = filepath.Dir(p)
			return filepath.SkipAll
		}
		return nil
	})
	if src == "" {
		return fmt.Errorf("7z.exe not found in the msi")
	}
	for _, n := range []string{"7z.exe", "7z.dll", "License.txt"} {
		b, err := os.ReadFile(filepath.Join(src, n))
		if err != nil {
			if n == "License.txt" {
				continue
			}
			return err
		}
		if err := os.WriteFile(filepath.Join(dest, n), b, 0o755); err != nil {
			return err
		}
	}
	return nil
}
