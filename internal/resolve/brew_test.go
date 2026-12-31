package resolve

import (
	"context"
	"testing"

	"github.com/BBDXF/oh-my-mise/internal/source"
)

func fm(name, up string, deps ...string) source.Package {
	f := source.Formula{Name: name, Dependencies: deps}
	f.URLs.Stable.URL = up
	return source.Package{Name: name, Raw: f}
}

func TestResolve(t *testing.T) {
	r := &BrewResolver{Registry: map[string]string{"ripgrep": "aqua:BurntSushi/ripgrep"}}
	cases := []struct {
		p       source.Package
		spec    string
		support bool
	}{
		{fm("ripgrep", "https://github.com/BurntSushi/ripgrep/archive/14.tar.gz"), "ripgrep", true},
		{fm("foo", "https://github.com/o/foo/archive/v1.tar.gz"), "github:o/foo", true},
		{fm("prettier", "https://registry.npmjs.org/prettier/-/prettier-3.0.0.tgz"), "npm:prettier", true},
		{fm("@scope/x", "https://registry.npmjs.org/@scope/x/-/x-1.tgz"), "npm:@scope/x", true},
		{fm("black", "https://files.pythonhosted.org/packages/ab/black-1.tar.gz"), "pipx:black", true},
		{fm("gnuthing", "https://ftpmirror.gnu.org/gnuthing-1.tar.gz", "a", "b"), "", false},
	}
	for _, c := range cases {
		got, err := r.Resolve(context.Background(), c.p)
		if err != nil || len(got) == 0 {
			t.Fatalf("%s: %v %v", c.p.Name, got, err)
		}
		if got[0].Spec != c.spec || got[0].Supported != c.support {
			t.Errorf("%s: got %+v want spec=%q supported=%v", c.p.Name, got[0], c.spec, c.support)
		}
	}
}

func TestReleaseCheck(t *testing.T) {
	r := &BrewResolver{ReleaseCheck: func(context.Context, string, string) (bool, error) { return false, nil }}
	got, _ := r.Resolve(context.Background(), fm("foo", "https://github.com/o/foo/archive/v1.tar.gz"))
	if got[0].Supported {
		t.Errorf("expected unsupported when no release asset: %+v", got[0])
	}
}
