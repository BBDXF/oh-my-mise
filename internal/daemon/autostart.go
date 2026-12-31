package daemon

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/config"
)

// Autostart describes how to run `omm serve` at login on this OS. Nothing is written unless Install is called.
type Autostart struct {
	Kind    string // systemd | launchd | schtasks
	Path    string // file to write (empty for schtasks)
	Content string // file content, or the schtasks command line
}

// PlanAutostart builds the per-user autostart definition for goos (no system-wide changes, no root).
func PlanAutostart(goos, exe, home, omHome string, omHomeFromEnv bool) (Autostart, error) {
	switch goos {
	case "linux":
		env := ""
		if omHomeFromEnv {
			env = fmt.Sprintf("Environment=\"OMM_HOME=%s\"\n", omHome)
		}
		return Autostart{Kind: "systemd", Path: filepath.Join(home, ".config", "systemd", "user", "omm.service"),
			Content: fmt.Sprintf("[Unit]\nDescription=oh-my-mise daemon (Web GUI, proxy, cache refresh)\n\n[Service]\n%sExecStart=%q serve\nRestart=on-failure\n\n[Install]\nWantedBy=default.target\n", env, exe)}, nil
	case "darwin":
		env := ""
		if omHomeFromEnv {
			env = fmt.Sprintf("  <key>EnvironmentVariables</key><dict><key>OMM_HOME</key><string>%s</string></dict>\n", xmlEsc(omHome))
		}
		return Autostart{Kind: "launchd", Path: filepath.Join(home, "Library", "LaunchAgents", "com.oh-my-mise.omm.plist"),
			Content: fmt.Sprintf("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n<plist version=\"1.0\"><dict>\n  <key>Label</key><string>com.oh-my-mise.omm</string>\n  <key>ProgramArguments</key><array><string>%s</string><string>serve</string></array>\n%s  <key>RunAtLoad</key><true/>\n  <key>KeepAlive</key><true/>\n  <key>StandardOutPath</key><string>%s</string>\n  <key>StandardErrorPath</key><string>%s</string>\n</dict></plist>\n", xmlEsc(exe), env, xmlEsc(LogPath()), xmlEsc(LogPath()))}, nil
	case "windows":
		return Autostart{Kind: "schtasks", Content: fmt.Sprintf(`schtasks /Create /F /SC ONLOGON /RL LIMITED /TN oh-my-mise /TR "\"%s\" serve"`, exe)}, nil
	}
	return Autostart{}, fmt.Errorf("autostart is not supported on %s", goos)
}

func xmlEsc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func CurrentAutostart() (Autostart, error) {
	exe, err := os.Executable()
	if err != nil {
		return Autostart{}, err
	}
	h, _ := os.UserHomeDir()
	return PlanAutostart(runtime.GOOS, exe, h, config.Home(), os.Getenv("OMM_HOME") != "")
}

// Install writes the definition and registers it (systemctl --user / launchctl / schtasks).
func (a Autostart) Install() error {
	switch a.Kind {
	case "systemd":
		if err := writeUserFile(a.Path, a.Content); err != nil {
			return err
		}
		if err := exec.Command("systemctl", "--user", "daemon-reload").Run(); err != nil {
			return fmt.Errorf("wrote %s, but systemctl failed: %w", a.Path, err)
		}
		return exec.Command("systemctl", "--user", "enable", "--now", "omm.service").Run()
	case "launchd":
		if err := writeUserFile(a.Path, a.Content); err != nil {
			return err
		}
		return exec.Command("launchctl", "load", "-w", a.Path).Run()
	case "schtasks":
		return runShell(a.Content)
	}
	return fmt.Errorf("unsupported")
}

func (a Autostart) Uninstall() error {
	switch a.Kind {
	case "systemd":
		_ = exec.Command("systemctl", "--user", "disable", "--now", "omm.service").Run()
		_ = os.Remove(a.Path)
		return exec.Command("systemctl", "--user", "daemon-reload").Run()
	case "launchd":
		_ = exec.Command("launchctl", "unload", "-w", a.Path).Run()
		return os.Remove(a.Path)
	case "schtasks":
		return exec.Command("schtasks", "/Delete", "/F", "/TN", "oh-my-mise").Run()
	}
	return fmt.Errorf("unsupported")
}

func writeUserFile(p, content string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(content), 0o644)
}
