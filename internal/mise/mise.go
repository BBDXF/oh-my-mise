// Package mise locates and runs the portable mise binary with isolated dirs.
package mise

import (
	"context"
	"os"
	"os/exec"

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
