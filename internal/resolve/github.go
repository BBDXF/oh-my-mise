package resolve

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"
)

// GitHubReleaseCheck reports whether the latest release of owner/repo has an asset that looks like it
// targets the current OS/arch. Name-based heuristic (same idea mise's github backend uses).
func GitHubReleaseCheck(ctx context.Context, owner, repo string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", owner, repo), nil)
	if t := os.Getenv("GITHUB_TOKEN"); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return false, nil // no releases at all
	}
	if resp.StatusCode != 200 {
		return false, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var rel struct {
		Assets []struct{ Name string } `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return false, err
	}
	for _, a := range rel.Assets {
		if assetMatches(strings.ToLower(a.Name), runtime.GOOS, runtime.GOARCH) {
			return true, nil
		}
	}
	return false, nil
}

func assetMatches(name, goos, goarch string) bool {
	osw := map[string][]string{"linux": {"linux"}, "darwin": {"darwin", "macos", "apple", "osx"}, "windows": {"windows", "win64", "win32", "pc-windows"}}[goos]
	arw := map[string][]string{"amd64": {"amd64", "x86_64", "x64", "64bit"}, "arm64": {"arm64", "aarch64"}}[goarch]
	for _, bad := range []string{".sha256", ".sig", ".asc", ".sbom", ".txt", ".pem", ".minisig", "checksums", ".md5", ".sha512", ".json", ".sha1"} {
		if strings.Contains(name, bad) {
			return false
		}
	}
	has := func(ws []string) bool {
		for _, w := range ws {
			if strings.Contains(name, w) {
				return true
			}
		}
		return false
	}
	return has(osw) && has(arw)
}
