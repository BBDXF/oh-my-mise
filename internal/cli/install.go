package cli

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/resolve"
	"github.com/BBDXF/oh-my-mise/internal/source"
	"github.com/BBDXF/oh-my-mise/internal/system"
	"github.com/spf13/cobra"
)

func installCmd() *cobra.Command {
	var yes, noCheck, local, dryRun bool
	var pick int
	cmd := &cobra.Command{
		Use:   "install <name[@version]|backend:spec[@version]>...",
		Short: "Find install candidates (mise registry, Scoop, brew upstream, OS), confirm, then `mise use`",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			if _, err := mise.Find(cfg); err != nil {
				return err
			}
			var failed []string
			for _, arg := range args {
				if err := installOne(c, cfg, arg, yes, noCheck, local, dryRun, pick); err != nil {
					fmt.Fprintf(c.ErrOrStderr(), "%s: %v\n", arg, err)
					failed = append(failed, arg)
				}
			}
			if len(failed) > 0 {
				return fmt.Errorf("not installed: %s", strings.Join(failed, ", "))
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "accept the best supported candidate without asking")
	cmd.Flags().IntVar(&pick, "pick", 0, "choose candidate N non-interactively")
	cmd.Flags().BoolVar(&noCheck, "no-check", false, "skip GitHub release-asset checks (offline)")
	cmd.Flags().BoolVar(&local, "local", false, "add to the project's mise.toml instead of the global config")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show the candidates and the command, install nothing")
	return cmd
}

// SplitVersion splits "name@1.2" -> ("name", "1.2"). A leading "@" (npm scope) is not a version separator.
func SplitVersion(arg string) (name, version string) {
	i := strings.LastIndex(arg, "@")
	if i <= 0 {
		return arg, ""
	}
	return arg[:i], arg[i+1:]
}

func installOne(c *cobra.Command, cfg config.Config, arg string, yes, noCheck, local, dryRun bool, pick int) error {
	name, version := SplitVersion(arg)
	cands, err := gather(c, cfg, name, !noCheck)
	if err != nil {
		return err
	}
	w := c.OutOrStdout()
	fmt.Fprintf(w, "candidates for %q:\n", arg)
	printCandidates(c, cands)
	chosen := -1
	switch {
	case pick > 0:
		chosen = pick - 1
	case yes:
		for i, cd := range cands {
			if cd.Supported {
				chosen = i
				break
			}
		}
	default:
		chosen = ask(c, cands)
	}
	if chosen < 0 || chosen >= len(cands) || !cands[chosen].Supported {
		return fmt.Errorf("nothing installed (no supported candidate chosen)")
	}
	spec := cands[chosen].Spec
	if version != "" {
		spec += "@" + version
	}
	margs := []string{"use"}
	if !local {
		margs = append(margs, "-g")
	}
	margs = append(margs, spec)
	fmt.Fprintf(w, "\n$ mise %s\n", strings.Join(margs, " "))
	if dryRun {
		return nil
	}
	m, err := mise.Command(c.Context(), cfg, margs...)
	if err != nil {
		return err
	}
	m.Stdin, m.Stdout, m.Stderr = os.Stdin, w, os.Stderr
	return m.Run()
}

func ask(c *cobra.Command, cands []resolve.Candidate) int {
	def := 0
	for i, cd := range cands {
		if cd.Supported {
			def = i + 1
			break
		}
	}
	if def == 0 {
		return -1
	}
	fmt.Fprintf(c.OutOrStdout(), "\nInstall which? [%d] (number, or n to cancel): ", def)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && strings.TrimSpace(line) == "" {
		return -1 // EOF / non-interactive: never install without an explicit answer (use --yes or --pick)
	}
	line = strings.TrimSpace(strings.ToLower(line))
	switch line {
	case "":
		return def - 1
	case "n", "no", "q":
		return -1
	}
	n, err := strconv.Atoi(line)
	if err != nil {
		return -1
	}
	return n - 1
}

// gather builds the candidate list for a name from every available source.
func gather(c *cobra.Command, cfg config.Config, name string, check bool) ([]resolve.Candidate, error) {
	// explicit backend spec: used as-is
	if i := strings.Index(name, ":"); i > 0 {
		return []resolve.Candidate{{Spec: name, Backend: name[:i], Confidence: 100, Supported: true, Notes: []string{"explicit spec"}}}, nil
	}
	var out []resolve.Candidate
	reg := mise.Registry(c.Context(), cfg)
	if spec, ok := reg[name]; ok {
		out = append(out, resolve.Candidate{Spec: name, Backend: "registry", Confidence: 95, Supported: true, Notes: []string{"mise registry (" + spec + ")"}})
	}
	if cfg.Scoop.Enabled {
		if p, ok := refresh.EnsureScoop(c.Context(), cfg, logTo(c)).Get(name); ok {
			out = append(out, scoopCandidate(cfg, p))
		}
	}
	if p, ok := brewGet(c, cfg, name); ok {
		r := &resolve.BrewResolver{Registry: reg}
		if check {
			r.ReleaseCheck = resolve.GitHubReleaseCheck
		}
		bc, err := r.Resolve(c.Context(), p)
		if err != nil {
			return nil, err
		}
		for _, cd := range bc {
			dup := false
			for _, e := range out {
				if e.Spec == cd.Spec {
					dup = true
				}
			}
			if !dup {
				cd.Notes = append([]string{"via brew index upstream"}, cd.Notes...)
				out = append(out, cd)
			}
		}
	}
	if cfg.System.Enabled {
		for _, m := range system.Detect(cfg.System.Managers) {
			pk, err := m.Search(c.Context(), name, 0)
			if err != nil {
				continue
			}
			for _, p := range system.Exact(pk, name) {
				out = append(out, resolve.Candidate{Backend: "system:" + m.Name, Confidence: 20, Supported: false,
					Command: m.InstallCommand(p.Name), Notes: []string{"OS package manager (" + m.Name + "): " + p.Desc}})
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%q not found in mise registry, Scoop or brew index (try `omm update`, or pass an explicit spec like github:owner/repo)", name)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && better(out[j], out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

// scoopCandidate describes a Scoop package, including what installing it involves.
func scoopCandidate(cfg config.Config, p source.Package) resolve.Candidate {
	e := p.Raw.(source.ScoopEntry)
	cd := resolve.Candidate{Spec: "scoop:" + p.Name, Backend: "scoop", Confidence: 90, Supported: true,
		Notes: []string{fmt.Sprintf("Scoop bucket %s, latest %s", e.Bucket, e.Version)}}
	cd.Notes = append(cd.Notes, source.FlagNotes(e.Flags)...)
	for _, f := range e.Flags {
		if f == "hooks" && !cfg.Scoop.Hooks {
			cd.Supported = false
			cd.Notes = append(cd.Notes, "refused: scoop.hooks=false (set it to true to allow hook scripts)")
		}
		if (f == "hooks" || f == "msi" || f == "inno") && runtime.GOOS != "windows" {
			cd.Confidence = 40
			cd.Notes = append(cd.Notes, "this package targets Windows; it will not run on "+runtime.GOOS)
		}
	}
	return cd
}

func better(a, b resolve.Candidate) bool {
	if a.Supported != b.Supported {
		return a.Supported
	}
	return a.Confidence > b.Confidence
}

func brewGet(c *cobra.Command, cfg config.Config, name string) (source.Package, bool) {
	if !cfg.Brew.Enabled {
		return source.Package{}, false
	}
	return refresh.EnsureBrew(c.Context(), cfg, logTo(c)).Get(name)
}
