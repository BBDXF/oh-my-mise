package resolve

import (
	"context"
	"os"
	"sort"
	"testing"

	"github.com/BBDXF/oh-my-mise/internal/source"
)

// OMM_STATS=1 OMM_HOME=<dir with cache/brew-formula.json> go test ./internal/resolve -run Stats -v
func TestStats(t *testing.T) {
	if os.Getenv("OMM_STATS") == "" {
		t.Skip("set OMM_STATS=1")
	}
	b := source.NewBrew("")
	ps, err := b.Search(context.Background(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	r := &BrewResolver{}
	count := map[string]int{}
	for _, p := range ps {
		c, _ := r.Resolve(context.Background(), p)
		count[c[0].Backend]++
	}
	var ks []string
	for k := range count {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	t.Logf("total=%d", len(ps))
	for _, k := range ks {
		t.Logf("%-8s %d", k, count[k])
	}
}
