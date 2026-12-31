package sevenzip

import (
	"archive/tar"
	"bytes"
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

	"github.com/ulikunitz/xz"
)

func TestAssetName(t *testing.T) {
	cases := []struct{ os, arch, ver, want string }{
		{"windows", "amd64", "26.07", "7z2607-x64.msi"},
		{"windows", "arm64", "26.07", "7z2607-x64.msi"},
		{"linux", "amd64", "26.07", "7z2607-linux-x64.tar.xz"},
		{"linux", "arm64", "26.07", "7z2607-linux-arm64.tar.xz"},
		{"darwin", "arm64", "26.07", "7z2607-mac.tar.xz"},
	}
	for _, c := range cases {
		got, err := AssetName(c.os, c.arch, c.ver)
		if err != nil || got != c.want {
			t.Errorf("%v: got %q %v", c, got, err)
		}
	}
	if _, err := AssetName("plan9", "amd64", "26.07"); err == nil {
		t.Error("unsupported platform accepted")
	}
}

func TestRegexpVer(t *testing.T) {
	if v := regexpVer("https://m.example/x/7z2607-linux-x64.tar.xz"); v != "26.07" {
		t.Errorf("ver %q", v)
	}
	if v := regexpVer("https://m.example/nothing.zip"); v != "" {
		t.Errorf("ver %q", v)
	}
}

// fake release: API with digests + a tar.xz holding an executable "7zz" (Linux/macOS path).
func TestInstallFromFakeRelease(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("tarball path only")
	}
	t.Setenv("OMM_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir()) // no system 7z
	var tb bytes.Buffer
	tw := tar.NewWriter(&tb)
	script := []byte("#!/bin/sh\necho fake 7zz\n")
	tw.WriteHeader(&tar.Header{Name: "7zz", Mode: 0o755, Size: int64(len(script)), Typeflag: tar.TypeReg})
	tw.Write(script)
	tw.Close()
	var xb bytes.Buffer
	xw, _ := xz.NewWriter(&xb)
	xw.Write(tb.Bytes())
	xw.Close()
	sum := sha256.Sum256(xb.Bytes())
	asset, _ := AssetName(runtime.GOOS, runtime.GOARCH, "99.01")

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			fmt.Fprintf(w, `{"tag_name":"99.01","assets":[{"name":%q,"digest":"sha256:%s"}]}`, asset, hex.EncodeToString(sum[:]))
		case "/rewrite/https://github.com/ip7z/7zip/releases/download/99.01/" + asset:
			w.Write(xb.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	o := Options{API: srv.URL + "/api", Rewrite: func(u string) string { return srv.URL + "/rewrite/" + u }}
	p, err := Ensure(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "7zz" {
		t.Fatalf("path %s", p)
	}
	if st, _ := os.Stat(p); st.Mode()&0o111 == 0 {
		t.Fatal("not executable")
	}
	// second call reuses the download
	if p2, err := Ensure(context.Background(), Options{}); err != nil || p2 != p {
		t.Fatalf("not reused: %v %v", p2, err)
	}
}

func TestChecksumMismatchRejected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	t.Setenv("OMM_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	asset, _ := AssetName(runtime.GOOS, runtime.GOARCH, "99.01")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" {
			fmt.Fprintf(w, `{"tag_name":"99.01","assets":[{"name":%q,"digest":"sha256:%s"}]}`, asset, "00ff")
			return
		}
		w.Write([]byte("tampered"))
	}))
	defer srv.Close()
	_, err := Install(context.Background(), Options{API: srv.URL + "/api", Rewrite: func(u string) string { return srv.URL + "/x/" + u }})
	if err == nil {
		t.Fatal("tampered download accepted")
	}
}
