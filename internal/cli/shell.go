package cli

import (
	"fmt"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/mise"
)

func quoteSh(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
func quoteFish(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}
func quotePS(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// ActivateScript renders the shell code that exports omm's environment overrides and activates the portable
// mise, so tools installed with omm are on PATH in the interactive shell.
func ActivateScript(shell string, cfg config.Config, miseBin string) (string, error) {
	var b strings.Builder
	switch shell {
	case "bash", "zsh":
		for _, kv := range mise.Overrides(cfg) {
			k, v, _ := strings.Cut(kv, "=")
			fmt.Fprintf(&b, "export %s=%s\n", k, quoteSh(v))
		}
		fmt.Fprintf(&b, "eval \"$(%s activate %s)\"\n", quoteSh(miseBin), shell)
	case "fish":
		for _, kv := range mise.Overrides(cfg) {
			k, v, _ := strings.Cut(kv, "=")
			fmt.Fprintf(&b, "set -gx %s %s\n", k, quoteFish(v))
		}
		fmt.Fprintf(&b, "%s activate fish | source\n", quoteFish(miseBin))
	case "pwsh", "powershell":
		for _, kv := range mise.Overrides(cfg) {
			k, v, _ := strings.Cut(kv, "=")
			fmt.Fprintf(&b, "$env:%s = %s\n", k, quotePS(v))
		}
		fmt.Fprintf(&b, "(& %s activate pwsh) | Out-String | Invoke-Expression\n", quotePS(miseBin))
	default:
		return "", fmt.Errorf("unsupported shell %q (bash, zsh, fish, pwsh)", shell)
	}
	return b.String(), nil
}
