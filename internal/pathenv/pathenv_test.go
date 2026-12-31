package pathenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlockAndIdempotentApply(t *testing.T) {
	d := t.TempDir()
	rc := filepath.Join(d, ".bashrc")
	os.WriteFile(rc, []byte("alias a=b\n"), 0o644)
	blk := Block("bash", "/opt/omm bin", "/data/o'mm", true)
	for _, w := range []string{`export OMM_HOME='/data/o'\''mm'`, `export PATH='/opt/omm bin':"$PATH"`, `eval "$(omm activate bash)"`} {
		if !strings.Contains(blk, w) {
			t.Fatalf("missing %q in\n%s", w, blk)
		}
	}
	ch, err := Apply(rc, blk, true)
	if err != nil || !ch {
		t.Fatal(ch, err)
	}
	ch, _ = Apply(rc, blk, true)
	if ch {
		t.Fatal("second install must be a no-op")
	}
	b, _ := os.ReadFile(rc)
	if strings.Count(string(b), BeginMark) != 1 || !strings.HasPrefix(string(b), "alias a=b\n") {
		t.Fatalf("content:\n%s", b)
	}
	if _, err := os.Stat(rc + ".omm-bak"); err != nil {
		t.Fatal("no backup")
	}
	if _, err := Apply(rc, blk, false); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(rc)
	if string(b) != "alias a=b\n" {
		t.Fatalf("uninstall left %q", b)
	}
}

func TestRCFilesOnlyExisting(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, ".zshrc"), nil, 0o644)
	r := RCFiles(d)
	if len(r) != 1 || r[0].Shell != "zsh" {
		t.Fatalf("%v", r)
	}
}

func TestWindowsPathList(t *testing.T) {
	l := PathAdd(`C:\a;C:\b`, `C:\omm`, `c:\A\`)
	if l != `C:\a;C:\b;C:\omm` {
		t.Fatalf("add: %s", l)
	}
	if got := PathRemove(l, `C:\OMM`, `C:\b`); got != `C:\a` {
		t.Fatalf("remove: %s", got)
	}
}
