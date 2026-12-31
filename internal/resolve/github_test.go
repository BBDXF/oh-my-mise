package resolve

import "testing"

func TestAssetMatches(t *testing.T) {
	cases := []struct {
		n, os, arch string
		want        bool
	}{
		{"ripgrep-14.1.1-x86_64-unknown-linux-musl.tar.gz", "linux", "amd64", true},
		{"ripgrep-14.1.1-aarch64-unknown-linux-gnu.tar.gz", "linux", "amd64", false},
		{"tool_1.0_windows_amd64.zip", "windows", "amd64", true},
		{"tool_1.0_checksums.txt", "linux", "amd64", false},
		{"tool-darwin-arm64.tar.gz", "darwin", "arm64", true},
		{"tool-linux-amd64.tar.gz.sha256", "linux", "amd64", false},
	}
	for _, c := range cases {
		if got := assetMatches(c.n, c.os, c.arch); got != c.want {
			t.Errorf("%s: got %v want %v", c.n, got, c.want)
		}
	}
}
