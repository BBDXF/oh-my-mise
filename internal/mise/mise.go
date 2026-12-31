// Package mise locates and runs the portable mise binary with isolated dirs.
package mise

import (
	"context"
	"os"
	"os/exec"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/config"
)

// Env returns the environment that isolates mise inside the portable home.
func Env(extra ...string) []string {
	env := append(os.Environ(),
		"MISE_DATA_DIR="+config.MiseData(),
		"MISE_CONFIG_DIR="+config.MiseConf(),
		"MISE_CACHE_DIR="+config.MiseCache(),
	)
	return append(env, extra...)
}

// Command builds an exec.Cmd for the portable mise (bundling/download TBD).
func Command(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, "mise", args...)
	c.Env = Env()
	return c
}

// Registry returns mise registry short name -> preferred backend spec, parsed from
// `mise registry`. Returns nil if mise is unavailable (resolution then skips this step).
func Registry(ctx context.Context) map[string]string {
	out, err := Command(ctx, "registry").Output()
	if err != nil {
		return nil
	}
	m := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 {
			m[f[0]] = f[1]
		}
	}
	return m
}
