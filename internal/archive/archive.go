// Package archive is omm's built-in extractor, so no external 7-Zip is needed. It detects the format by
// content (not file name: Scoop renames files with "#/dl.7z"), and supports 7z (incl. SFX stubs), zip,
// tar, gzip, bzip2, xz, zstd (alone or around a tar) and rar. msi / Inno Setup are not archives in this
// sense (Windows msiexec / innounp handle them).
package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/klauspost/compress/zstd"
	"github.com/nwaples/rardecode/v2"
	"github.com/xi2/xz"
)

type Format string

const (
	SevenZ Format = "7z"
	Zip    Format = "zip"
	Tar    Format = "tar"
	Gzip   Format = "gzip"
	Bzip2  Format = "bzip2"
	Xz     Format = "xz"
	Zstd   Format = "zstd"
	Rar    Format = "rar"
)

var sig7z = []byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C}

// Detect returns the format of the file and, for 7z, the offset of the signature (non-zero for SFX).
func Detect(path string) (Format, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	head := make([]byte, 1<<20) // SFX stubs are a few hundred KB
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	switch {
	case bytes.HasPrefix(head, sig7z):
		return SevenZ, 0, nil
	case bytes.HasPrefix(head, []byte("PK\x03\x04")), bytes.HasPrefix(head, []byte("PK\x05\x06")):
		return Zip, 0, nil
	case bytes.HasPrefix(head, []byte{0x1f, 0x8b}):
		return Gzip, 0, nil
	case bytes.HasPrefix(head, []byte("BZh")):
		return Bzip2, 0, nil
	case bytes.HasPrefix(head, []byte{0xfd, '7', 'z', 'X', 'Z', 0}):
		return Xz, 0, nil
	case bytes.HasPrefix(head, []byte{0x28, 0xb5, 0x2f, 0xfd}):
		return Zstd, 0, nil
	case bytes.HasPrefix(head, []byte("Rar!\x1a\x07")):
		return Rar, 0, nil
	case len(head) > 262 && string(head[257:262]) == "ustar":
		return Tar, 0, nil
	}
	if i := bytes.Index(head, sig7z); i > 0 { // self-extracting 7z: stub + archive
		return SevenZ, int64(i), nil
	}
	return "", 0, fmt.Errorf("unrecognized archive format: %s", path)
}

// Extract unpacks src into dest. If extractDir is set, only that subdirectory of the archive is
// extracted and hoisted to dest (Scoop's extract_dir). Existing directories in dest are merged.
func Extract(src, dest, extractDir string) error {
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".omm-extract-")
	if err != nil {
		if err2 := os.MkdirAll(filepath.Dir(dest), 0o755); err2 != nil {
			return err
		}
		if tmp, err = os.MkdirTemp(filepath.Dir(dest), ".omm-extract-"); err != nil {
			return err
		}
	}
	defer os.RemoveAll(tmp)
	if err := extractInto(src, tmp, 0); err != nil {
		return err
	}
	root := tmp
	if extractDir != "" {
		root = filepath.Join(tmp, filepath.FromSlash(strings.ReplaceAll(extractDir, "\\", "/")))
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			return fmt.Errorf("extract_dir %q not found in %s", extractDir, filepath.Base(src))
		}
	}
	return mergeInto(root, dest)
}

func extractInto(src, dest string, depth int) error {
	if depth > 3 {
		return fmt.Errorf("archive nested too deeply")
	}
	format, off, err := Detect(src)
	if err != nil {
		// not a format we read natively (e.g. an NSIS installer): fall back to 7-Zip
		if ferr := extractExternal(src, dest); ferr != nil {
			return fmt.Errorf("%w; fallback: %v", err, ferr)
		}
		return nil
	}
	switch format {
	case SevenZ:
		return extract7z(src, dest, off)
	case Zip:
		return extractZip(src, dest)
	case Rar:
		return extractRar(src, dest)
	case Tar:
		f, err := os.Open(src)
		if err != nil {
			return err
		}
		defer f.Close()
		return extractTar(f, dest)
	default: // single-stream compressors: may wrap a tar
		return extractStream(src, dest, format, depth)
	}
}

func safeJoin(dest, name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	p := filepath.Join(dest, filepath.FromSlash(name))
	if p != filepath.Clean(dest) && !strings.HasPrefix(p, filepath.Clean(dest)+string(os.PathSeparator)) {
		return "", fmt.Errorf("unsafe path in archive: %q", name)
	}
	return p, nil
}

func writeFile(p string, r io.Reader, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if mode == 0 {
		mode = 0o644
	}
	out, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode|0o200)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, r); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func extract7z(src, dest string, off int64) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	st, _ := f.Stat()
	r, err := sevenzip.NewReader(io.NewSectionReader(f, off, st.Size()-off), st.Size()-off)
	if err != nil {
		return fmt.Errorf("7z: %w", err)
	}
	for _, e := range r.File {
		p, err := safeJoin(dest, e.Name)
		if err != nil {
			return err
		}
		if e.FileInfo().IsDir() {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		rc, err := e.Open()
		if err != nil {
			return fmt.Errorf("7z: %s: %w", e.Name, err)
		}
		err = writeFile(p, rc, e.Mode())
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func extractZip(src, dest string) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, e := range z.File {
		p, err := safeJoin(dest, e.Name)
		if err != nil {
			return err
		}
		if e.FileInfo().IsDir() {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		rc, err := e.Open()
		if err != nil {
			return err
		}
		err = writeFile(p, rc, e.Mode())
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func extractRar(src, dest string) error {
	r, err := rardecode.OpenReader(src)
	if err != nil {
		return fmt.Errorf("rar: %w", err)
	}
	defer r.Close()
	for {
		h, err := r.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("rar: %w", err)
		}
		p, err := safeJoin(dest, h.Name)
		if err != nil {
			return err
		}
		if h.IsDir {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := writeFile(p, r, 0o644); err != nil {
			return err
		}
	}
}

func extractTar(r io.Reader, dest string) error {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("tar: %w", err)
		}
		p, err := safeJoin(dest, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := writeFile(p, tr, os.FileMode(h.Mode)); err != nil {
				return err
			}
		}
		// symlinks/hardlinks are skipped on purpose (Windows, and path-escape risk)
	}
}

func extractStream(src, dest string, format Format, depth int) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	var r io.Reader
	switch format {
	case Gzip:
		g, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer g.Close()
		r = g
	case Bzip2:
		r = bzip2.NewReader(f)
	case Xz:
		x, err := xz.NewReader(f, 0) // xi2/xz also reads BCJ-filtered streams (7-Zip's own release tarballs)
		if err != nil {
			return err
		}
		r = x
	case Zstd:
		z, err := zstd.NewReader(f)
		if err != nil {
			return err
		}
		defer z.Close()
		r = z
	}
	// decompress to a temp file, then recurse so a tar (or another layer) is detected by content
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".omm-stream-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()
	if inner, _, err := Detect(tmp.Name()); err == nil && inner != "" {
		return extractInto(tmp.Name(), dest, depth+1)
	}
	// a bare compressed file: keep its name without the compression suffix
	name := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	if name == "" || name == filepath.Base(src) {
		name = "out"
	}
	in, err := os.Open(tmp.Name())
	if err != nil {
		return err
	}
	defer in.Close()
	return writeFile(filepath.Join(dest, name), in, 0o644)
}

// mergeInto moves the entries of src into dest, merging existing directories.
func mergeInto(src, dest string) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	ents, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range ents {
		from, to := filepath.Join(src, e.Name()), filepath.Join(dest, e.Name())
		if st, err := os.Stat(to); err == nil {
			if e.IsDir() && st.IsDir() {
				if err := mergeInto(from, to); err != nil {
					return err
				}
				continue
			}
			if err := os.RemoveAll(to); err != nil {
				return err
			}
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
	}
	return nil
}
