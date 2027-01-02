package source

import "testing"

func TestRankPackagesMultiWord(t *testing.T) {
	items := []struct{ name, desc string }{
		{"fonts-firacode", "Monospaced font with programming ligatures"},
		{"fonts-cascadia-code", "Monospaced font for Windows Terminal"},
		{"fonttools", "Library for manipulating fonts"},
		{"ripgrep", "fast grep"},
	}
	at := func(i int) (string, string, Package) {
		x := items[i]
		return x.name, x.desc, Package{Name: x.name, Desc: x.desc}
	}
	cases := []struct {
		q    string
		want string
	}{
		{"fira code", "fonts-firacode"},
		{"cascadia code", "fonts-cascadia-code"},
		{"monospaced ligatures", "fonts-firacode"},
		{"ripgrep", "ripgrep"},
	}
	for _, c := range cases {
		got := rankPackages(len(items), at, c.q, 10)
		if len(got) == 0 || got[0].Name != c.want {
			t.Errorf("rankPackages(%q): got %+v, want first %q", c.q, got, c.want)
		}
	}
	if got := rankPackages(len(items), at, "   ", 10); len(got) != 0 {
		t.Errorf("blank query: %+v", got)
	}
	if got := rankPackages(len(items), at, "fira nonexistent", 10); len(got) != 0 {
		t.Errorf("all tokens must match: %+v", got)
	}
}
