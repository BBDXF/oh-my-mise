package verify

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVerify(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	os.WriteFile(p, []byte("hello"), 0o644)
	const h = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if err := CheckFile(p, h); err != nil {
		t.Fatal(err)
	}
	if err := CheckFile(p, "00"+h[2:]); err == nil {
		t.Fatal("mismatch accepted")
	}
	m := ParseSums(h + "  mise-v1-linux-x64.tar.gz\n" + h + " *other.zip\nbad line\n")
	if m["mise-v1-linux-x64.tar.gz"] != h || m["other.zip"] != h || len(m) != 2 {
		t.Fatalf("%v", m)
	}
	if Digest("sha256:abc") != "abc" || Digest("md5:abc") != "" || Digest("") != "" {
		t.Fatal("digest")
	}
}
