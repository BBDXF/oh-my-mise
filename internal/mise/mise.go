// Package mise locates, bootstraps and runs the portable mise with isolated dirs.
package mise

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/cache"
	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/netx"
	"github.com/BBDXF/oh-my-mise/internal/verify"
)

func exeName() string {
	if runtime.GOOS == "windows" {
		return "mise.exe"
	}
	return "mise"
}

// Find returns the mise binary: config mise.bin > portable $OMM_HOME/bin > PATH.
func Find(cfg config.Config) (string, error) {
	if cfg.Mise.Bin != "" {
		return cfg.Mise.Bin, nil
	}
	p := filepath.Join(config.Bin(), exeName())
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	if p, err := exec.LookPath("mise"); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("mise not found: run `omm setup` to install a portable mise")
}

// Overrides returns the KEY=VALUE pairs omm adds to mise's environment: isolated dirs, config-derived
// plugin options and proxy. `omm activate` prints exactly these.
func Overrides(cfg config.Config) []string {
	o := []string{
		"MISE_DATA_DIR=" + config.MiseData(),
		"MISE_CONFIG_DIR=" + config.MiseConf(),
		"MISE_CACHE_DIR=" + config.MiseCache(),
		"OMM_SCOOP_BUCKETS=" + strings.Join(cfg.Scoop.Buckets, ","),
		"OMM_CACHE_TTL_HOURS=" + ttlHours(cfg),
		"OMM_SCOOP_HOOKS=" + boolEnv(cfg.Scoop.Hooks),
		"OMM_EXE=" + selfExe(), // lets plugins call the built-in extractor: `omm extract`
		"OMM_SCOOP_DIR=" + cache.Path("scoop"),
	}
	var extra []string
	for n, r := range cfg.Scoop.ExtraBuckets {
		extra = append(extra, n+"="+r)
	}
	sort.Strings(extra)
	o = append(o, "OMM_SCOOP_EXTRA_BUCKETS="+strings.Join(extra, ","))
	keys := make([]string, 0, len(cfg.Mise.Env))
	for k := range cfg.Mise.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if cfg.Net.HostsIP && netx.IsProxyEnvKey(k) {
			continue
		}
		o = append(o, k+"="+cfg.Mise.Env[k])
	}
	o = append(o, netx.LocalProxyEnv(cfg.Net)...)
	return o
}

// Env returns the process environment plus Overrides. When hosts_ip is enabled the inherited
// proxy variables are removed first, so mise runs with one unified local proxy configuration
// instead of duplicate HTTP/HTTPS/ALL_PROXY values with mixed destinations.
func Env(cfg config.Config) []string {
	if !cfg.Net.HostsIP {
		return append(os.Environ(), Overrides(cfg)...)
	}
	base := make([]string, 0, len(os.Environ())+8)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if netx.IsProxyEnvKey(k) {
			continue
		}
		base = append(base, kv)
	}
	return append(base, Overrides(cfg)...)
}

// Command builds an exec.Cmd for the portable mise.
func Command(ctx context.Context, cfg config.Config, args ...string) (*exec.Cmd, error) {
	bin, err := Find(cfg)
	if err != nil {
		return nil, err
	}
	c := exec.CommandContext(ctx, bin, args...)
	c.Env = Env(cfg)
	return c, nil
}

// Registry returns mise registry short name -> preferred backend spec (nil if mise is unavailable).
func Registry(ctx context.Context, cfg config.Config) map[string]string {
	c, err := Command(ctx, cfg, "registry")
	if err != nil {
		return nil
	}
	out, err := c.Output()
	if err != nil {
		return nil
	}
	m := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) >= 2 {
			m[f[0]] = f[1]
		}
	}
	return m
}

// platformAsset returns the mise release asset suffix for this OS/arch.
func platformAsset() (suffix string, err error) {
	var os_, arch string
	switch runtime.GOOS {
	case "linux":
		os_ = "linux"
	case "darwin":
		os_ = "macos"
	case "windows":
		os_ = "windows"
	default:
		return "", fmt.Errorf("unsupported OS %s", runtime.GOOS)
	}
	switch runtime.GOARCH {
	case "amd64":
		arch = "x64"
	case "arm64":
		arch = "arm64"
	default:
		return "", fmt.Errorf("unsupported arch %s", runtime.GOARCH)
	}
	ext := ".tar.gz"
	if os_ == "windows" {
		ext = ".zip"
	}
	return os_ + "-" + arch + ext, nil
}

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"` // "sha256:..."
	} `json:"assets"`
}

// Setup downloads the portable mise into $OMM_HOME/bin. Metadata and asset downloads use the
// same fallback chain as the gateway (upstream proxy > hosts IP > mirrors > direct), so a first
// run without direct GitHub access can still bootstrap mise through seed mirrors.
func Setup(ctx context.Context, cfg config.Config, logf func(string, ...any)) (string, error) {
	suffix, err := platformAsset()
	if err != nil {
		return "", err
	}
	api := "https://api.github.com/repos/" + cfg.Mise.Repo + "/releases/latest"
	if cfg.Mise.Version != "" {
		api = "https://api.github.com/repos/" + cfg.Mise.Repo + "/releases/tags/" + cfg.Mise.Version
	}
	header := http.Header{}
	if t := os.Getenv("GITHUB_TOKEN"); t != "" {
		header.Set("Authorization", "Bearer "+t)
	}
	var rel release
	if _, err := netx.FetchSourceJSONOpts(ctx, cfg.Net, api,
		netx.SourceOptions{Header: header, VerifyMirror: cfg.Net.VerifyMetadata}, &rel); err != nil {
		return "", fmt.Errorf("query %s: %w (hint: set GITHUB_TOKEN if rate-limited, or net.upstream_proxy)", api, err)
	}
	var url, want string
	for _, a := range rel.Assets {
		if strings.HasSuffix(a.Name, suffix) && strings.HasPrefix(a.Name, "mise-v") {
			url = a.URL
			if cfg.Net.VerifyChecksums {
				want = verify.Digest(a.Digest)
				if want == "" { // older API without digests: the release's SHASUMS256.txt
					want = sumsFor(ctx, cfg.Net, rel, a.Name)
				}
			}
			break
		}
	}
	if url == "" {
		return "", fmt.Errorf("no asset *%s in release %s", suffix, rel.Tag)
	}
	logf("downloading %s (%s)", url, rel.Tag)
	tmp, err := os.CreateTemp("", "mise-dl-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	tmp.Close()
	if _, err := netx.DownloadSourceFile(ctx, cfg.Net, url, nil, tmp.Name()); err != nil {
		return "", err
	}
	if !cfg.Net.VerifyChecksums {
		logf("warning: net.verify_checksums=false; skipping SHA256 verification of the mise archive")
	} else if want == "" {
		logf("warning: no sha256 published for this mise release; the download is NOT verified")
	} else if err := verify.CheckFile(tmp.Name(), want); err != nil {
		return "", fmt.Errorf("mise download rejected (mirror tampering or corruption?): %w", err)
	}
	if err := os.MkdirAll(config.Bin(), 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(config.Bin(), exeName())
	if strings.HasSuffix(suffix, ".zip") {
		err = extractZip(tmp.Name(), dest)
	} else {
		err = extractTarGz(tmp.Name(), dest)
	}
	if err != nil {
		return "", err
	}
	return dest, os.Chmod(dest, 0o755)
}

// sumsFor reads the release's SHASUMS256.txt through the fallback chain for one asset.
func sumsFor(ctx context.Context, cfg config.Net, rel release, asset string) string {
	for _, a := range rel.Assets {
		if a.Name != "SHASUMS256.txt" {
			continue
		}
		if b, _, err := netx.FetchSourceBytes(ctx, cfg, a.URL, nil); err == nil {
			// mise lists entries like "./mise-v1-linux-x64.tar.gz"
			return verify.ParseSums(strings.ReplaceAll(string(b), "./", ""))[asset]
		}
	}
	return ""
}

func extractTarGz(src, dest string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return fmt.Errorf("mise binary not found in archive")
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == "mise" && strings.Contains(h.Name, "bin/") {
			return writeFile(dest, tr)
		}
	}
}

func extractZip(src, dest string) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		if strings.EqualFold(filepath.Base(f.Name), "mise.exe") {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			defer rc.Close()
			return writeFile(dest, rc)
		}
	}
	return fmt.Errorf("mise.exe not found in archive")
}

func writeFile(dest string, r io.Reader) error {
	out, err := os.OpenFile(dest+".tmp", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, r); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(dest+".tmp", dest)
}

func ttlHours(cfg config.Config) string {
	d := cfg.CacheTTL()
	if d <= 0 {
		return "0"
	}
	return strconv.FormatFloat(d.Hours(), 'f', -1, 64)
}

func boolEnv(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func selfExe() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	return p
}
