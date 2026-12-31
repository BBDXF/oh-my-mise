package source

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

func fakeAquaYAML() string {
	var b strings.Builder
	b.WriteString("packages:\n")
	for i := 0; i < 600; i++ {
		fmt.Fprintf(&b, "  - type: github_release\n    repo_owner: o%d\n    repo_name: tool%d\n    description: tool number %d\n", i, i, i)
	}
	b.WriteString("  - type: github_release\n    repo_owner: BurntSushi\n    repo_name: ripgrep\n    description: fast grep\n    aliases:\n      - name: rg/ripgrep\n")
	b.WriteString("  - type: go_install\n    repo_owner: x\n    repo_name: skipme\n")
	b.WriteString("  - type: http\n    name: kubernetes/kubectl\n    description: k8s cli\n")
	return b.String()
}

func TestParseAquaRegistry(t *testing.T) {
	ps, err := ParseAquaRegistry([]byte(fakeAquaYAML()))
	if err != nil {
		t.Fatal(err)
	}
	var rg, kc, skip bool
	for _, p := range ps {
		rg = rg || p.ID == "BurntSushi/ripgrep" && p.Repo == "ripgrep"
		kc = kc || p.ID == "kubernetes/kubectl" && p.Repo == "kubectl"
		skip = skip || p.Repo == "skipme"
	}
	if !rg || !kc || skip {
		t.Fatalf("rg=%v kc=%v skip=%v", rg, kc, skip)
	}
	if _, err := ParseAquaRegistry([]byte("packages: []")); err == nil {
		t.Fatal("truncated registry accepted")
	}
}

func TestAquaSearchAndLookup(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	ps, _ := ParseAquaRegistry([]byte(fakeAquaYAML()))
	a := NewAqua("", nil)
	a.cache = ps
	got, _ := a.Search(context.Background(), "ripgrep", 5)
	if len(got) == 0 || got[0].Name != "aqua:BurntSushi/ripgrep" {
		t.Fatalf("%v", got)
	}
	if l := a.Lookup("rg/ripgrep"); len(l) != 1 {
		t.Fatalf("alias lookup %v", l)
	}
	if l := a.Lookup("RIPGREP"); len(l) != 1 {
		t.Fatalf("ci lookup %v", l)
	}
}

func TestCondaSubdirAndParse(t *testing.T) {
	if CondaSubdir("windows", "amd64") != "win-64" || CondaSubdir("darwin", "arm64") != "osx-arm64" || CondaSubdir("plan9", "x") != "" {
		t.Fatal("subdir")
	}
	var b strings.Builder
	b.WriteString(`{"packages":{`)
	for i := 0; i < 1100; i++ {
		fmt.Fprintf(&b, `"p%d":{"version":"1.%d","summary":"s%d","subdirs":["noarch"]},`, i, i, i)
	}
	b.WriteString(`"ripgrep":{"version":"16.0.0","summary":"grep","description":"long\nmore","home":"https://h","subdirs":["linux-64","osx-arm64","win-64","linux-aarch64","osx-64","win-arm64"]}}}`)
	ps, err := ParseChannelData([]byte(b.String()))
	if err != nil || len(ps) != 1101 {
		t.Fatal(err, len(ps))
	}
	t.Setenv("OMM_HOME", t.TempDir())
	c := NewConda("", nil)
	if _, ok := c.Get("ripgrep"); ok {
		t.Fatal("must be unavailable without an index")
	}
	data, _ := json.Marshal(ps)
	writeAtomic(c.Path, data)
	sub := CondaSubdir(runtime.GOOS, runtime.GOARCH)
	if sub == "" {
		t.Skip("no conda subdir for this platform")
	}
	p, ok := c.Get("ripgrep")
	if !ok || p.Name != "conda:ripgrep" || p.Version != "16.0.0" {
		t.Fatalf("%v %v", p, ok)
	}
	got, _ := c.Search(context.Background(), "ripgrep", 3)
	if len(got) != 1 {
		t.Fatalf("%v", got)
	}
}
