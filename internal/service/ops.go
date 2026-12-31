package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/netx"
)

// UseArgs is the `mise use` command line for installing spec (optionally pinned) globally or locally.
func UseArgs(spec, version string, local bool) []string {
	args := []string{"use"}
	if !local {
		args = append(args, "-g")
	}
	if version != "" {
		spec += "@" + version
	}
	return append(args, spec)
}

// UnuseArgs removes a tool from config and prunes it (keepConfig: only delete the installation).
func UnuseArgs(specs []string, keepConfig, local bool) []string {
	args := []string{"unuse"}
	if keepConfig {
		args = []string{"uninstall"}
	} else if !local {
		args = append(args, "-g")
	}
	return append(args, specs...)
}

// RunMise runs the portable mise, streaming stdout+stderr to out.
func RunMise(ctx context.Context, cfg config.Config, out io.Writer, args ...string) error {
	m, err := mise.Command(ctx, cfg, args...)
	if err != nil {
		return err
	}
	m.Stdout, m.Stderr = out, out
	return m.Run()
}

type Tool struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Installed bool   `json:"installed"`
	Active    bool   `json:"active"`
	Config    string `json:"config,omitempty"`
}

// ListTools returns the tools known to the portable mise.
func ListTools(ctx context.Context, cfg config.Config, installedOnly bool) ([]Tool, error) {
	args := []string{"ls", "--json"}
	if installedOnly {
		args = append(args, "--installed")
	}
	m, err := mise.Command(ctx, cfg, args...)
	if err != nil {
		return nil, err
	}
	out, err := m.Output()
	if err != nil {
		return nil, fmt.Errorf("mise ls: %w", err)
	}
	var raw map[string][]struct {
		Version   string `json:"version"`
		Installed bool   `json:"installed"`
		Active    bool   `json:"active"`
		Source    struct {
			Path string `json:"path"`
		} `json:"source"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, err
	}
	var tools []Tool
	for n, vs := range raw {
		for _, v := range vs {
			tools = append(tools, Tool{n, v.Version, v.Installed, v.Active, v.Source.Path})
		}
	}
	sortTools(tools)
	return tools, nil
}

func sortTools(t []Tool) {
	for i := 1; i < len(t); i++ {
		for j := i; j > 0 && (t[j].Name < t[j-1].Name || t[j].Name == t[j-1].Name && t[j].Version < t[j-1].Version); j-- {
			t[j], t[j-1] = t[j-1], t[j]
		}
	}
}

// ApplyMirrors probes (if needed) and writes/removes mise url_replacements according to cfg.Net.Mirrors.
func ApplyMirrors(ctx context.Context, cfg config.Config, force bool, w io.Writer) error {
	if !cfg.Net.Mirrors {
		if err := netx.ApplyMise(cfg.Net, nil); err != nil {
			return err
		}
		fmt.Fprintln(w, "mirrors disabled: removed", netx.MiseConfFile())
		return nil
	}
	res, err := netx.Best(ctx, cfg.Net, cfg.CacheTTL(), force)
	if err != nil {
		return err
	}
	best := netx.Usable(res, cfg.Net.MirrorMax)
	if len(best) == 0 {
		_ = netx.ApplyMise(cfg.Net, nil)
		return fmt.Errorf("no healthy mirror found (%d probed); direct access is used. Try `omm net probe` later or set net.mirror_manual", len(res.Mirrors))
	}
	if err := netx.ApplyMise(cfg.Net, best); err != nil {
		return err
	}
	fmt.Fprintf(w, "mirrors enabled: %s -> %s\n", netx.MiseConfFile(), best[0].URL)
	fmt.Fprintln(w, netx.Attribution)
	return nil
}

// ValidSpec rejects specs that could be mistaken for mise flags or contain whitespace/control characters.
func ValidSpec(spec string) error {
	if spec == "" || strings.HasPrefix(spec, "-") || strings.ContainsAny(spec, " \t\r\n\x00") {
		return fmt.Errorf("invalid tool spec %q", spec)
	}
	return nil
}

// Versions lists the versions mise can install for a tool (oldest first, as `mise ls-remote`). A bare name
// that mise does not know is retried as a Scoop package, which also exposes old versions from the bucket history.
func Versions(ctx context.Context, cfg config.Config, spec string) ([]string, error) {
	if err := ValidSpec(spec); err != nil {
		return nil, err
	}
	try := func(s string) ([]string, error) {
		m, err := mise.Command(ctx, cfg, "ls-remote", s)
		if err != nil {
			return nil, err
		}
		out, err := m.Output()
		if err != nil {
			return nil, err
		}
		var vs []string
		for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				vs = append(vs, l)
			}
		}
		return vs, nil
	}
	vs, err := try(spec)
	if (err != nil || len(vs) == 0) && !strings.Contains(spec, ":") && cfg.Scoop.Enabled {
		if v2, err2 := try("scoop:" + spec); err2 == nil && len(v2) > 0 {
			return v2, nil
		}
	}
	if err != nil {
		return nil, fmt.Errorf("mise ls-remote %s: %w", spec, err)
	}
	return vs, nil
}
