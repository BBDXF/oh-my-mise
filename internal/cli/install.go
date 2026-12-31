package cli

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/daemon"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/resolve"
	"github.com/BBDXF/oh-my-mise/internal/service"
	"github.com/spf13/cobra"
)

func installCmd() *cobra.Command {
	var yes, noCheck, local, dryRun bool
	var pick int
	cmd := &cobra.Command{
		Use:   "install [name[@version]|backend:spec[@version]]...",
		Short: "Find install candidates (mise registry, Scoop, brew upstream, OS), confirm, then `mise use`",
		Args:  cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) == 0 { // like mise: install everything the project's mise.toml asks for
				return execMise(c, []string{"install"})
			}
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
	cands, err := service.Candidates(c.Context(), cfg, name, !noCheck, logTo(c))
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
	margs := service.UseArgs(cands[chosen].Spec, version, local)
	fmt.Fprintf(w, "\n$ mise %s\n", strings.Join(margs, " "))
	if dryRun {
		return nil
	}
	if dc := daemon.Connect(); dc != nil { // a daemon is running: let it run the job (one queue, its proxy)
		fmt.Fprintln(w, "(running via the omm daemon)")
		return dc.Submit(c.Context(), "/api/install", map[string]any{"name": name, "spec": cands[chosen].Spec, "version": version, "local": local}, w)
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
