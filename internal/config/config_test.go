package config

import (
	"os"
	"reflect"
	"testing"

	toml "github.com/pelletier/go-toml/v2"
)

func TestSetGet(t *testing.T) {
	c := Default()
	c, err := Set(c, "net.mirrors", "true")
	if err != nil || !c.Net.Mirrors {
		t.Fatalf("set bool: %v %+v", err, c.Net)
	}
	c, err = Set(c, "net.mirror_manual", `["https://gh-proxy.com"]`)
	if err != nil || len(c.Net.MirrorManual) != 1 {
		t.Fatalf("set list: %v %+v", err, c.Net)
	}
	c, err = Set(c, "brew.api", "https://mirrors.example/x.json")
	if err != nil || c.Brew.API != "https://mirrors.example/x.json" {
		t.Fatalf("bare string: %v %q", err, c.Brew.API)
	}
	if _, err = Set(c, "nope.x", "1"); err == nil {
		t.Fatal("unknown key accepted")
	}
	v, err := Get(c, "net.mirror_max")
	if err != nil || v != "3" {
		t.Fatalf("get: %q %v", v, err)
	}
}

// The commented template must parse and equal the defaults (except scoop.enabled, which is OS-dependent).
func TestTemplateMatchesDefaults(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	if err := os.WriteFile(Path(), []byte(Template), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Default()
	a, _ := toml.Marshal(got)
	b, _ := toml.Marshal(want)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("template drifted from defaults:\n got %s\nwant %s", a, b)
	}
}

func TestNetVerificationDefaultsOff(t *testing.T) {
	d := Default()
	if d.Net.VerifyMetadata || d.Net.VerifyChecksums {
		t.Fatalf("verification checks should be opt-in: metadata=%v checksums=%v", d.Net.VerifyMetadata, d.Net.VerifyChecksums)
	}
}

func TestSearchGithubMinResultsDefaultAndSet(t *testing.T) {
	d := Default()
	if d.Search.GithubMinResults != 10 {
		t.Fatalf("default github_min_results = %d, want 10", d.Search.GithubMinResults)
	}
	c, err := Set(Default(), "search.github_min_results", "0")
	if err != nil || c.Search.GithubMinResults != 0 {
		t.Fatalf("set 0: %v %+v", err, c.Search)
	}
	v, err := Get(Default(), "search.github_min_results")
	if err != nil || v != "10" {
		t.Fatalf("get: %q %v", v, err)
	}
}

func TestHomeOrder(t *testing.T) {
	t.Setenv("OMM_HOME", "/x/y")
	if Home() != "/x/y" {
		t.Fatal("OMM_HOME must win")
	}
}
