package selfupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		tag, cur string
		want     bool
	}{
		{"v0.2.0", "v0.1.1", true}, {"v0.1.1", "v0.1.1", false}, {"v0.1.0", "v0.1.1", false},
		{"v1.0.0", "v0.9.9", true}, {"v0.10.0", "v0.9.0", true}, {"v0.2.0", "dev-abc", false}, {"v0.2.0", "dev", false},
	}
	for _, c := range cases {
		if Newer(c.tag, c.cur) != c.want {
			t.Errorf("Newer(%s,%s) != %v", c.tag, c.cur, c.want)
		}
	}
}

func TestAssetName(t *testing.T) {
	if AssetName("v1.2.3", "windows", "amd64") != "omm-v1.2.3-windows-amd64.zip" || AssetName("v1.2.3", "linux", "arm64") != "omm-v1.2.3-linux-arm64.tar.gz" {
		t.Fatal("asset names")
	}
}

func fakeRelease(t *testing.T, tag, binContent string, tamper bool) (*httptest.Server, string) {
	if runtime.GOOS == "windows" {
		t.Skip("tar.gz fixture is for unix targets")
	}
	name := AssetName(tag, runtime.GOOS, runtime.GOARCH)
	dir := fmt.Sprintf("omm-%s-%s-%s", tag, runtime.GOOS, runtime.GOARCH)
	var tb bytes.Buffer
	gz := gzip.NewWriter(&tb)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: dir + "/omm", Mode: 0o755, Size: int64(len(binContent)), Typeflag: tar.TypeReg})
	tw.Write([]byte(binContent))
	tw.Close()
	gz.Close()
	sum := sha256.Sum256(tb.Bytes())
	hexsum := hex.EncodeToString(sum[:])
	served := tb.Bytes()
	if tamper {
		served = append([]byte("x"), served...)
	}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			fmt.Fprintf(w, `{"tag_name":%q,"assets":[{"name":%q,"browser_download_url":"%s/dl","digest":"sha256:%s"},{"name":"SHA256SUMS","browser_download_url":"%s/sums"}]}`, tag, name, srv.URL, hexsum, srv.URL)
		case "/dl":
			w.Write(served)
		case "/sums":
			fmt.Fprintf(w, "%s  %s\n", hexsum, name)
		default:
			http.NotFound(w, r)
		}
	}))
	return srv, srv.URL + "/latest"
}

func TestApplyReplacesBinary(t *testing.T) {
	srv, api := fakeRelease(t, "v0.2.0", "NEW", false)
	defer srv.Close()
	dir := t.TempDir()
	exe := filepath.Join(dir, "omm")
	os.WriteFile(exe, []byte("OLD"), 0o755)
	os.MkdirAll(filepath.Join(dir, "omm-data"), 0o755)
	os.WriteFile(filepath.Join(dir, "omm-data", "config.toml"), []byte("keep"), 0o644)
	tag, err := Apply(context.Background(), Options{API: api, Current: "v0.1.1", Exe: exe})
	if err != nil || tag != "v0.2.0" {
		t.Fatal(tag, err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "NEW" {
		t.Fatalf("binary not replaced: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "omm-data", "config.toml")); string(b) != "keep" {
		t.Fatal("data touched")
	}
	if _, err := os.Stat(exe + ".old"); err == nil {
		t.Fatal(".old left behind")
	}
}

func TestApplyRefusals(t *testing.T) {
	srv, api := fakeRelease(t, "v0.2.0", "NEW", false)
	defer srv.Close()
	exe := filepath.Join(t.TempDir(), "omm")
	os.WriteFile(exe, []byte("OLD"), 0o755)
	if _, err := Apply(context.Background(), Options{API: api, Current: "v0.2.0", Exe: exe}); err == nil {
		t.Fatal("same version must not update")
	}
	if _, err := Apply(context.Background(), Options{API: api, Current: "dev-abc", Exe: exe}); err == nil {
		t.Fatal("dev build must need --force")
	}
	if _, err := Apply(context.Background(), Options{API: api, Current: "dev-abc", Exe: exe, Force: true}); err != nil {
		t.Fatal(err)
	}
}

func TestApplyRejectsTamperedDownload(t *testing.T) {
	srv, api := fakeRelease(t, "v0.2.0", "NEW", true)
	defer srv.Close()
	exe := filepath.Join(t.TempDir(), "omm")
	os.WriteFile(exe, []byte("OLD"), 0o755)
	if _, err := Apply(context.Background(), Options{API: api, Current: "v0.1.0", Exe: exe}); err == nil {
		t.Fatal("tampered download accepted")
	}
	if b, _ := os.ReadFile(exe); string(b) != "OLD" {
		t.Fatal("binary replaced despite checksum failure")
	}
}
