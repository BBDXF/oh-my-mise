package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/pathenv"
	"github.com/spf13/cobra"
)

func exeDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return filepath.Dir(exe), nil
}

func winPlan() (dirs []string, vars map[string]string, err error) {
	d, err := exeDir()
	if err != nil {
		return nil, nil, err
	}
	return []string{d, filepath.Join(config.MiseData(), "shims")}, map[string]string{
		"MISE_DATA_DIR": config.MiseData(), "MISE_CONFIG_DIR": config.MiseConf(), "MISE_CACHE_DIR": config.MiseCache(),
	}, nil
}

func pathCmd() *cobra.Command {
	p := &cobra.Command{Use: "path", Short: "Put omm and your installed tools on PATH (explicit, reversible; omm never does this on its own)"}
	run := func(install bool) func(*cobra.Command, []string) error {
		return func(c *cobra.Command, _ []string) error { return applyPath(c.OutOrStdout(), install) }
	}
	p.AddCommand(
		&cobra.Command{Use: "print", Short: "Show what `install` would change", RunE: func(c *cobra.Command, _ []string) error {
			w := c.OutOrStdout()
			if runtime.GOOS == "windows" {
				dirs, vars, err := winPlan()
				if err != nil {
					return err
				}
				fmt.Fprintln(w, "user PATH += ", dirs)
				for k, v := range vars {
					fmt.Fprintf(w, "user env  %s=%s\n", k, v)
				}
				return nil
			}
			dir, _ := exeDir()
			h, _ := os.UserHomeDir()
			for _, f := range pathenv.RCFiles(h) {
				fmt.Fprintf(w, "# would edit %s\n%s", f.Path, pathenv.Block(f.Shell, dir, config.Home(), os.Getenv("OMM_HOME") != ""))
			}
			return nil
		}},
		&cobra.Command{Use: "install", Short: "Add omm and its tools to PATH (shell rc block / Windows user environment)", RunE: run(true)},
		&cobra.Command{Use: "uninstall", Short: "Remove exactly what `install` added", RunE: run(false)},
	)
	return p
}

// applyPath adds (install) or removes omm from PATH: rc-file block on Unix, user environment on Windows.
func applyPath(w io.Writer, install bool) error {
	if runtime.GOOS == "windows" {
		dirs, vars, err := winPlan()
		if err != nil {
			return err
		}
		if err := pathenv.ApplyWindows(install, dirs, vars); err != nil {
			return err
		}
		fmt.Fprintln(w, "user environment updated (PATH + MISE_* dirs); open a new terminal to pick it up")
		return nil
	}
	dir, err := exeDir()
	if err != nil {
		return err
	}
	h, _ := os.UserHomeDir()
	files := pathenv.RCFiles(h)
	if len(files) == 0 {
		if !install {
			return nil
		}
		return fmt.Errorf("no ~/.bashrc, ~/.zshrc or fish config found; add `eval \"$(omm activate bash)\"` to your shell's startup file yourself")
	}
	for _, f := range files {
		blk := pathenv.Block(f.Shell, dir, config.Home(), os.Getenv("OMM_HOME") != "")
		ch, err := pathenv.Apply(f.Path, blk, install)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "%-4s %s  %s\n", f.Shell, f.Path, map[bool]string{true: "updated", false: "unchanged"}[ch])
	}
	if install {
		fmt.Fprintln(w, "open a new terminal (or `source` the file); undo with `omm path uninstall` (a one-time .omm-bak copy was kept)")
	}
	return nil
}
