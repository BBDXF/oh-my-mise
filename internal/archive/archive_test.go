package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

func TestExtract7z(t *testing.T) { // fixture made with real 7-Zip 26.07
	d := t.TempDir()
	if err := Extract("testdata/fixture.7z", d, ""); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(d, "pkg/bin/tool.exe")) != "hello\n" || read(t, filepath.Join(d, "top.txt")) != "top\n" {
		t.Fatal("content mismatch")
	}
}

func TestExtract7zExtractDirAndRename(t *testing.T) {
	// Scoop renames downloads ("#/dl.7z"): detection must use content, not the name
	tmp := t.TempDir()
	src := filepath.Join(tmp, "weird.bin")
	b, _ := os.ReadFile("testdata/fixture.7z")
	os.WriteFile(src, b, 0o644)
	d := filepath.Join(tmp, "out")
	if err := Extract(src, d, "pkg\\bin"); err != nil { // backslashes as in manifests
		t.Fatal(err)
	}
	if read(t, filepath.Join(d, "tool.exe")) != "hello\n" {
		t.Fatal("extract_dir not hoisted")
	}
	if _, err := os.Stat(filepath.Join(d, "top.txt")); err == nil {
		t.Fatal("files outside extract_dir leaked")
	}
	if err := Extract(src, filepath.Join(tmp, "o2"), "nope"); err == nil {
		t.Fatal("missing extract_dir must fail")
	}
}

func TestExtractSFX(t *testing.T) {
	tmp := t.TempDir()
	b, _ := os.ReadFile("testdata/fixture.7z")
	stub := bytes.Repeat([]byte("MZ-stub"), 5000)
	src := filepath.Join(tmp, "setup.exe")
	os.WriteFile(src, append(stub, b...), 0o644)
	f, off, err := Detect(src)
	if err != nil || f != SevenZ || off != int64(len(stub)) {
		t.Fatalf("detect sfx: %v %v %d", f, err, off)
	}
	if err := Extract(src, filepath.Join(tmp, "o"), ""); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(tmp, "o/top.txt")) != "top\n" {
		t.Fatal("sfx content")
	}
}

func tarBytes(t *testing.T) []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, body := range map[string]string{"app-1.0/bin/x": "xx", "app-1.0/README": "r"} {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	return buf.Bytes()
}

func TestExtractTarVariants(t *testing.T) {
	raw := tarBytes(t)
	var gz, xzb, zs bytes.Buffer
	gw := gzip.NewWriter(&gz)
	gw.Write(raw)
	gw.Close()
	xw, _ := xz.NewWriter(&xzb)
	xw.Write(raw)
	xw.Close()
	zw, _ := zstd.NewWriter(&zs)
	zw.Write(raw)
	zw.Close()
	for name, data := range map[string][]byte{"a.tar": raw, "a.tgz": gz.Bytes(), "a.tar.xz": xzb.Bytes(), "a.tar.zst": zs.Bytes()} {
		tmp := t.TempDir()
		src := filepath.Join(tmp, name)
		os.WriteFile(src, data, 0o644)
		d := filepath.Join(tmp, "o")
		if err := Extract(src, d, "app-1.0"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if read(t, filepath.Join(d, "bin/x")) != "xx" {
			t.Fatalf("%s: content", name)
		}
	}
}

func TestExtractZipAndSingleGz(t *testing.T) {
	tmp := t.TempDir()
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	w, _ := zw.Create("d/a.txt")
	w.Write([]byte("A"))
	zw.Close()
	zp := filepath.Join(tmp, "a.zip")
	os.WriteFile(zp, zb.Bytes(), 0o644)
	if err := Extract(zp, filepath.Join(tmp, "z"), ""); err != nil || read(t, filepath.Join(tmp, "z/d/a.txt")) != "A" {
		t.Fatalf("zip: %v", err)
	}
	var gz bytes.Buffer
	g := gzip.NewWriter(&gz)
	g.Write([]byte("plain text file"))
	g.Close()
	gp := filepath.Join(tmp, "tool.txt.gz")
	os.WriteFile(gp, gz.Bytes(), 0o644)
	if err := Extract(gp, filepath.Join(tmp, "g"), ""); err != nil || read(t, filepath.Join(tmp, "g/tool.txt")) != "plain text file" {
		t.Fatalf("bare gz: %v", err)
	}
}

func TestZipSlipRejected(t *testing.T) {
	tmp := t.TempDir()
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	w, _ := zw.Create("../evil.txt")
	w.Write([]byte("x"))
	zw.Close()
	zp := filepath.Join(tmp, "evil.zip")
	os.WriteFile(zp, zb.Bytes(), 0o644)
	if err := Extract(zp, filepath.Join(tmp, "o"), ""); err == nil {
		t.Fatal("path traversal accepted")
	}
	if _, err := os.Stat(filepath.Join(tmp, "evil.txt")); err == nil {
		t.Fatal("file escaped")
	}
}

func TestMergeExisting(t *testing.T) {
	tmp := t.TempDir()
	d := filepath.Join(tmp, "out")
	os.MkdirAll(filepath.Join(d, "pkg"), 0o755)
	os.WriteFile(filepath.Join(d, "pkg", "keep.txt"), []byte("k"), 0o644)
	if err := Extract("testdata/fixture.7z", d, ""); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(d, "pkg/keep.txt")) != "k" || read(t, filepath.Join(d, "pkg/bin/tool.exe")) != "hello\n" {
		t.Fatal("directories not merged")
	}
}
