package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BBDXF/oh-my-mise/internal/config"
)

func TestActivateScript(t *testing.T) {
	t.Setenv("OMM_HOME", "/home/u/.omm it's")
	cfg := config.Default()
	sh, err := ActivateScript("bash", cfg, "/opt/mise bin/mise")
	if err != nil {
		t.Fatal(err)
	}
	want := `export MISE_DATA_DIR='` + strings.ReplaceAll(config.MiseData(), "'", `'\''`) + `'`
	if !strings.Contains(sh, want) {
		t.Errorf("bash quoting:\n%s", sh)
	}
	if !strings.Contains(sh, `eval "$('/opt/mise bin/mise' activate bash)"`) {
		t.Errorf("bash activate:\n%s", sh)
	}
	ps, _ := ActivateScript("pwsh", cfg, `C:\m\mise.exe`)
	if !strings.Contains(ps, `$env:MISE_DATA_DIR = `) || !strings.Contains(ps, `(& 'C:\m\mise.exe' activate pwsh)`) {
		t.Errorf("pwsh:\n%s", ps)
	}
	fs, _ := ActivateScript("fish", cfg, "/m/mise")
	if !strings.Contains(fs, "set -gx MISE_CONFIG_DIR ") || !strings.Contains(fs, "activate fish | source") {
		t.Errorf("fish:\n%s", fs)
	}
	if _, err := ActivateScript("tcsh", cfg, "/m"); err == nil {
		t.Error("unsupported shell accepted")
	}
}

func TestAddRemoveBucket(t *testing.T) {
	cfg := config.Default()
	if err := addBucket(&cfg, "games", nil); err != nil || cfg.Scoop.Buckets[len(cfg.Scoop.Buckets)-1] != "games" {
		t.Fatalf("add known: %v %v", err, cfg.Scoop.Buckets)
	}
	n := len(cfg.Scoop.Buckets)
	_ = addBucket(&cfg, "games", nil)
	if len(cfg.Scoop.Buckets) != n {
		t.Fatal("duplicate add")
	}
	if err := addBucket(&cfg, "mine", nil); err == nil {
		t.Fatal("unknown bucket without repo accepted")
	}
	if err := addBucket(&cfg, "mine", []string{"bad"}); err == nil {
		t.Fatal("bad repo accepted")
	}
	if err := addBucket(&cfg, "mine", []string{"me/scoop-mine"}); err != nil || cfg.Scoop.ExtraBuckets["mine"] != "me/scoop-mine" {
		t.Fatalf("add custom: %v", err)
	}
	if !removeBucket(&cfg, "mine") || !removeBucket(&cfg, "games") || removeBucket(&cfg, "games") {
		t.Fatal("remove semantics")
	}
}

func TestSafeToPurge(t *testing.T) {
	d := t.TempDir()
	if err := safeToPurge("/", "/home/u"); err == nil {
		t.Fatal("root accepted")
	}
	if err := safeToPurge("/home/u", "/home/u"); err == nil {
		t.Fatal("user home accepted")
	}
	if err := safeToPurge(d, "/home/u"); err == nil {
		t.Fatal("empty dir accepted")
	}
	os.MkdirAll(filepath.Join(d, "mise"), 0o755)
	if err := safeToPurge(d, "/home/u"); err != nil {
		t.Fatal(err)
	}
}
