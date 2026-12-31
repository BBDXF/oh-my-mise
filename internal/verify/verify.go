// Package verify holds the small checksum helpers shared by every download omm makes itself (mise binary,
// 7-Zip, omm self-update). Mirrors and proxies are untrusted transports: a digest from the GitHub release
// API (or a SHA256SUMS file from the same release) is what makes a mirrored download acceptable.
package verify

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

// SHA256File returns the hex sha256 of a file.
func SHA256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// CheckFile fails unless the file's sha256 equals want (hex, case-insensitive).
func CheckFile(path, want string) error {
	got, err := SHA256File(path)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, strings.TrimSpace(want)) {
		return fmt.Errorf("sha256 mismatch for %s: got %s, want %s", path, got, want)
	}
	return nil
}

// ParseSums parses `sha256sum` output ("<hex>  <name>" or "<hex> *<name>") into name -> hex.
func ParseSums(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 || len(f[0]) != 64 {
			continue
		}
		out[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
	}
	return out
}

// Digest strips the "sha256:" prefix GitHub puts on asset digests ("" if it is another algorithm / empty).
func Digest(d string) string {
	if strings.HasPrefix(d, "sha256:") {
		return strings.TrimPrefix(d, "sha256:")
	}
	return ""
}
