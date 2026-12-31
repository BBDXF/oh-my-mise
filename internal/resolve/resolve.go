// Package resolve turns a catalog Package into mise-installable candidates.
// Nothing is installed here: candidates are presented to the user, and only a
// confirmed one is written to mise config and installed.
package resolve

import (
	"context"

	"github.com/BBDXF/oh-my-mise/internal/source"
)

// Candidate is one way to install a package with mise.
type Candidate struct {
	Spec       string   `json:"spec"`              // mise tool spec, e.g. "aqua:BurntSushi/ripgrep", "github:o/r", "npm:pkg", "scoop:app"
	Backend    string   `json:"backend"`           // aqua | github | npm | pipx | cargo | scoop ...
	Confidence int      `json:"confidence"`        // 0-100, higher is preferred
	Notes      []string `json:"notes"`             // e.g. "release has linux-x86_64 asset", "checksum available"
	Command    string   `json:"command,omitempty"` // for non-mise candidates: the command the user should run themselves
	Supported  bool     `json:"supported"`         // false => shown as explanation only (source-only, needs scripts...)
}

type Resolver interface {
	Resolve(ctx context.Context, p source.Package) ([]Candidate, error)
}
