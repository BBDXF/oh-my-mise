// Package pathenv is the explicit, reversible way to put omm and the tools it installs on PATH.
// omm never does this on its own: `omm path print` shows the plan, `omm path install` applies it and
// `omm path uninstall` undoes exactly that.
//
//   - Linux/macOS: one marked block appended to the rc files of shells you have (bash/zsh/fish):
//     omm's directory on PATH + `omm activate <shell>` (portable mise dirs, per-project versions).
//   - Windows: the per-user environment (registry): omm's directory and mise's shims directory on the user
//     PATH, plus MISE_* data/config/cache dirs, so tools work from any shell without a profile edit.
package pathenv

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	BeginMark = "# >>> oh-my-mise >>>"
	EndMark   = "# <<< oh-my-mise <<<"
)

// Block renders the rc-file block for a shell ("bash", "zsh", "fish").
func Block(shell, exeDir, omHome string, homeFromEnv bool) string {
	var b strings.Builder
	b.WriteString(BeginMark + "\n")
	switch shell {
	case "fish":
		if homeFromEnv {
			fmt.Fprintf(&b, "set -gx OMM_HOME %s\n", fishQuote(omHome))
		}
		fmt.Fprintf(&b, "fish_add_path %s\n", fishQuote(exeDir))
		b.WriteString("omm activate fish | source\n")
	default:
		if homeFromEnv {
			fmt.Fprintf(&b, "export OMM_HOME=%s\n", shQuote(omHome))
		}
		fmt.Fprintf(&b, "export PATH=%s:\"$PATH\"\n", shQuote(exeDir))
		fmt.Fprintf(&b, "eval \"$(omm activate %s)\"\n", shell)
	}
	b.WriteString(EndMark + "\n")
	return b.String()
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
func fishQuote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

// RCFile is a shell startup file that exists (or that we would create for the user's login shell).
type RCFile struct {
	Shell string
	Path  string
}

// RCFiles lists the startup files to edit: every one of bash/zsh/fish that already exists.
func RCFiles(home string) []RCFile {
	cands := []RCFile{
		{"bash", filepath.Join(home, ".bashrc")},
		{"zsh", filepath.Join(home, ".zshrc")},
		{"fish", filepath.Join(home, ".config", "fish", "config.fish")},
	}
	var out []RCFile
	for _, c := range cands {
		if _, err := os.Stat(c.Path); err == nil {
			out = append(out, c)
		}
	}
	return out
}

// Upsert returns content with our block inserted (or replaced if present); idempotent.
func Upsert(content, block string) string {
	content = Remove(content)
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content + block
}

// Remove strips our block (and nothing else).
func Remove(content string) string {
	i := strings.Index(content, BeginMark)
	j := strings.Index(content, EndMark)
	if i < 0 || j < i {
		return content
	}
	j += len(EndMark)
	if j < len(content) && content[j] == '\n' {
		j++
	}
	return content[:i] + content[j:]
}

// Apply writes (install=true) or removes our block in the file, keeping a one-time .omm-bak copy.
func Apply(path, block string, install bool) (changed bool, err error) {
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	var next string
	if install {
		next = Upsert(string(old), block)
	} else {
		next = Remove(string(old))
	}
	if next == string(old) {
		return false, nil
	}
	if bak := path + ".omm-bak"; len(old) > 0 {
		if _, e := os.Stat(bak); e != nil {
			_ = os.WriteFile(bak, old, 0o644)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(path, []byte(next), 0o644)
}

// PathList helpers for the Windows user PATH (semicolon separated). Entries compare case-insensitively.
func PathAdd(list string, dirs ...string) string {
	parts := splitPath(list)
	for _, d := range dirs {
		if !hasPath(parts, d) {
			parts = append(parts, d)
		}
	}
	return strings.Join(parts, ";")
}

func PathRemove(list string, dirs ...string) string {
	var keep []string
	for _, p := range splitPath(list) {
		if !hasPath(dirs, p) {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, ";")
}

func splitPath(l string) []string {
	var out []string
	for _, p := range strings.Split(l, ";") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func hasPath(list []string, d string) bool {
	d = strings.TrimRight(strings.ToLower(d), `\/`)
	for _, p := range list {
		if strings.TrimRight(strings.ToLower(p), `\/`) == d {
			return true
		}
	}
	return false
}
